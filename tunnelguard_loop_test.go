package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"
)

type resetCall struct {
	publicKey string
	endpoint  string
}

// fakeDriver is a WireguardDriver that returns canned results and records
// the calls that change state.
type fakeDriver struct {
	mu sync.Mutex

	peers       map[string]Peer
	getPeersErr error
	endpoints   map[string]string
	attachErr   error
	resetErr    error
	tunnelUp    bool
	tunnelUpErr error
	startErr    error

	// blockGetPeers makes GetPeers hang until ctx is cancelled, like a wg
	// command stuck on a slow resolver.
	blockGetPeers bool
	// getPeersStarted is closed when GetPeers is first entered.
	getPeersStarted chan struct{}

	resets       []resetCall
	startCalls   int
	tunnelChecks int
}

func (f *fakeDriver) GetPeers(ctx context.Context) (map[string]Peer, error) {
	if f.getPeersStarted != nil {
		select {
		case <-f.getPeersStarted:
		default:
			close(f.getPeersStarted)
		}
	}
	if f.blockGetPeers {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getPeersErr != nil {
		return nil, f.getPeersErr
	}
	out := make(map[string]Peer, len(f.peers))
	for k, v := range f.peers {
		out[k] = v
	}
	return out, nil
}

func (f *fakeDriver) AttachEndpoints(peers map[string]Peer) (map[string]Peer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.attachErr != nil {
		return nil, f.attachErr
	}
	out := make(map[string]Peer, len(peers))
	for k, p := range peers {
		p.Endpoint = f.endpoints[k]
		out[k] = p
	}
	return out, nil
}

func (f *fakeDriver) ResetPeer(_ context.Context, publicKey string, endpoint string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets = append(f.resets, resetCall{publicKey, endpoint})
	return f.resetErr
}

func (f *fakeDriver) StartTunnel(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startCalls++
	return f.startErr
}

func (f *fakeDriver) IsTunnelUp(_ context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tunnelChecks++
	return f.tunnelUp, f.tunnelUpErr
}

// resetMetrics gives the test a clean copy of the global metrics and restores
// the previous state afterwards.
func resetMetrics(t *testing.T) {
	t.Helper()
	prev := metrics
	metrics = Metrics{
		Version:                  map[string]string{"go": "test", "app": "test"},
		ErrorsTotal:              map[string]int64{},
		PeerResets:               map[string]*peerMetricValue{},
		LatestHandshakeTimestamp: map[string]*peerMetricValue{},
	}
	t.Cleanup(func() { metrics = prev })
}

func handshakeAgo(d time.Duration) *time.Time {
	ts := time.Now().Add(-d)
	return &ts
}

func TestConditionallyResetPeers_ResetsOnlyStaleResettablePeers(t *testing.T) {
	resetMetrics(t)
	driver := &fakeDriver{
		tunnelUp: true,
		peers: map[string]Peer{
			"fresh":     {PublicKey: "fresh", HandshakeLastSeen: handshakeAgo(10 * time.Second)},
			"stale":     {PublicKey: "stale", HandshakeLastSeen: handshakeAgo(10 * time.Minute)},
			"never":     {PublicKey: "never"},
			"stale-ip":  {PublicKey: "stale-ip", HandshakeLastSeen: handshakeAgo(10 * time.Minute)},
			"no-config": {PublicKey: "no-config", HandshakeLastSeen: handshakeAgo(10 * time.Minute)},
		},
		endpoints: map[string]string{
			"fresh":    "fresh.example.com:51820",
			"stale":    "stale.example.com:51820",
			"never":    "never.example.com:51820",
			"stale-ip": "192.0.2.1:51820",
		},
	}
	tg := &Tunnelguard{wg: driver, peerNames: map[string]string{"stale": "Stale Peer"}}

	wait := tg.conditionallyResetPeers(context.Background())

	got := make([]string, 0, len(driver.resets))
	for _, r := range driver.resets {
		got = append(got, r.publicKey)
		if r.endpoint != driver.endpoints[r.publicKey] {
			t.Errorf("peer %s reset with endpoint %q, want %q", r.publicKey, r.endpoint, driver.endpoints[r.publicKey])
		}
	}
	slices.Sort(got)
	if want := []string{"never", "stale"}; !slices.Equal(got, want) {
		t.Errorf("reset peers = %v, want %v", got, want)
	}

	if wait != defaultWaitSeconds {
		t.Errorf("wait = %v, want %v after resetting stale peers", wait, float64(defaultWaitSeconds))
	}
	if driver.startCalls != 0 {
		t.Errorf("StartTunnel called %d times, want 0", driver.startCalls)
	}

	if v := metrics.PeerResets["stale"]; v == nil || v.Value != 1 || v.PeerName != "Stale Peer" {
		t.Errorf("PeerResets[stale] = %+v, want value 1 and name 'Stale Peer'", v)
	}
	if len(metrics.LatestHandshakeTimestamp) != len(driver.peers) {
		t.Errorf("handshake metrics exported for %d peers, want %d", len(metrics.LatestHandshakeTimestamp), len(driver.peers))
	}
	if v := metrics.LatestHandshakeTimestamp["never"]; v == nil || v.Value != 0 || !v.Resettable {
		t.Errorf("LatestHandshakeTimestamp[never] = %+v, want value 0, resettable", v)
	}
	if v := metrics.LatestHandshakeTimestamp["stale-ip"]; v == nil || v.Resettable {
		t.Errorf("LatestHandshakeTimestamp[stale-ip] = %+v, want not resettable", v)
	}
}

func TestConditionallyResetPeers_AllFreshWaitsUntilOldestWouldExpire(t *testing.T) {
	resetMetrics(t)
	driver := &fakeDriver{
		tunnelUp: true,
		peers: map[string]Peer{
			"a": {PublicKey: "a", HandshakeLastSeen: handshakeAgo(60 * time.Second)},
		},
		endpoints: map[string]string{"a": "a.example.com:51820"},
	}
	tg := &Tunnelguard{wg: driver}

	wait := tg.conditionallyResetPeers(context.Background())

	if len(driver.resets) != 0 {
		t.Errorf("unexpected resets: %v", driver.resets)
	}
	// 180s timeout - 60s age + 1s; allow some slack for test execution time.
	if wait < 119 || wait > 122 {
		t.Errorf("wait = %v, want ~121", wait)
	}
}

func TestConditionallyResetPeers_DriverErrors(t *testing.T) {
	boom := errors.New("boom")
	stalePeers := map[string]Peer{
		"a": {PublicKey: "a", HandshakeLastSeen: handshakeAgo(10 * time.Minute)},
	}
	endpoints := map[string]string{"a": "a.example.com:51820"}

	tests := []struct {
		name           string
		driver         *fakeDriver
		wantErrorKey   string
		wantStartCalls int
	}{
		{
			name:           "get peers fails, tunnel down",
			driver:         &fakeDriver{getPeersErr: boom, tunnelUp: false},
			wantErrorKey:   "get_peers",
			wantStartCalls: 1,
		},
		{
			name:           "get peers fails, tunnel up",
			driver:         &fakeDriver{getPeersErr: boom, tunnelUp: true},
			wantErrorKey:   "get_peers",
			wantStartCalls: 0,
		},
		{
			name:           "get peers fails, tunnel state unknown",
			driver:         &fakeDriver{getPeersErr: boom, tunnelUpErr: boom},
			wantErrorKey:   "get_peers",
			wantStartCalls: 1,
		},
		{
			name:           "attach endpoints fails",
			driver:         &fakeDriver{peers: stalePeers, attachErr: boom, tunnelUp: false},
			wantErrorKey:   "get_endpoint",
			wantStartCalls: 1,
		},
		{
			name:           "reset peer fails",
			driver:         &fakeDriver{peers: stalePeers, endpoints: endpoints, resetErr: boom, tunnelUp: false},
			wantErrorKey:   "reset_peer",
			wantStartCalls: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetMetrics(t)
			tg := &Tunnelguard{wg: tt.driver}

			wait := tg.conditionallyResetPeers(context.Background())

			if wait != defaultWaitSeconds {
				t.Errorf("wait = %v, want %v", wait, float64(defaultWaitSeconds))
			}
			if got := metrics.ErrorsTotal[tt.wantErrorKey]; got != 1 {
				t.Errorf("ErrorsTotal[%s] = %d, want 1 (all: %v)", tt.wantErrorKey, got, metrics.ErrorsTotal)
			}
			if tt.driver.tunnelChecks != 1 {
				t.Errorf("IsTunnelUp called %d times, want 1", tt.driver.tunnelChecks)
			}
			if tt.driver.startCalls != tt.wantStartCalls {
				t.Errorf("StartTunnel called %d times, want %d", tt.driver.startCalls, tt.wantStartCalls)
			}
		})
	}
}

func TestLoop_WritesMetricsAtStartupAndStopsOnCancel(t *testing.T) {
	resetMetrics(t)
	metricsFile := filepath.Join(t.TempDir(), "tunnelguard.prom")
	writer, err := NewMetricsWriter(metricsFile)
	if err != nil {
		t.Fatal(err)
	}
	driver := &fakeDriver{
		tunnelUp: true,
		peers: map[string]Peer{
			"a": {PublicKey: "a", HandshakeLastSeen: handshakeAgo(time.Second)},
		},
		endpoints: map[string]string{"a": "a.example.com:51820"},
	}
	tg := &Tunnelguard{wg: driver, metricsWriter: writer}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wg := &sync.WaitGroup{}
	wg.Add(1)
	done := make(chan struct{})
	go func() {
		tg.Loop(ctx, wg)
		close(done)
	}()

	// The next tick is ~3 minutes away, so the file can only come from the
	// write at startup.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(metricsFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("metrics file not written at startup")
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Loop did not return after context cancellation")
	}
	wg.Wait()
}

func TestResetBackoffDelay(t *testing.T) {
	tests := []struct {
		attempts int
		want     time.Duration
	}{
		{1, 30 * time.Second},
		{2, time.Minute},
		{3, 2 * time.Minute},
		{4, 4 * time.Minute},
		{5, 8 * time.Minute},
		{6, 8 * time.Minute},
		{100, 8 * time.Minute},
	}
	for _, tt := range tests {
		if got := resetBackoffDelay(tt.attempts); got != tt.want {
			t.Errorf("resetBackoffDelay(%d) = %s, want %s", tt.attempts, got, tt.want)
		}
	}
}

func TestConditionallyResetPeers_BacksOffWhilePeerStaysStale(t *testing.T) {
	resetMetrics(t)
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	now := start
	driver := &fakeDriver{
		tunnelUp:  true,
		peers:     map[string]Peer{"a": {PublicKey: "a"}}, // never handshakes
		endpoints: map[string]string{"a": "a.example.com:51820"},
	}
	tg := &Tunnelguard{wg: driver, now: func() time.Time { return now }}

	steps := []struct {
		at        time.Duration
		wantReset bool
	}{
		{0, true},                  // first reset is immediate
		{10 * time.Second, false},  // backing off (30s)
		{30 * time.Second, true},   // second reset, next gap 60s
		{60 * time.Second, false},  //
		{90 * time.Second, true},   // third reset, next gap 2m
		{180 * time.Second, false}, //
		{210 * time.Second, true},  // fourth reset
	}
	for _, step := range steps {
		now = start.Add(step.at)
		before := len(driver.resets)
		tg.conditionallyResetPeers(context.Background())
		if gotReset := len(driver.resets) > before; gotReset != step.wantReset {
			t.Fatalf("at +%s: reset = %v, want %v", step.at, gotReset, step.wantReset)
		}
	}

	// The peer recovers: its backoff state is forgotten ...
	hs := now
	driver.peers["a"] = Peer{PublicKey: "a", HandshakeLastSeen: &hs}
	now = now.Add(10 * time.Second)
	tg.conditionallyResetPeers(context.Background())
	if _, ok := tg.resetBackoff["a"]; ok {
		t.Fatal("backoff state kept for a peer that is no longer stale")
	}

	// ... so when it goes stale again, it is reset immediately.
	now = hs.Add(handshakeTimeout)
	before := len(driver.resets)
	tg.conditionallyResetPeers(context.Background())
	if len(driver.resets) != before+1 {
		t.Fatal("peer that went stale again was not reset immediately")
	}
}

func TestConditionallyResetPeers_ChecksTunnelOncePerTick(t *testing.T) {
	resetMetrics(t)
	driver := &fakeDriver{
		tunnelUp: false,
		resetErr: errors.New("boom"),
		peers: map[string]Peer{
			"a": {PublicKey: "a"},
			"b": {PublicKey: "b"},
			"c": {PublicKey: "c"},
		},
		endpoints: map[string]string{
			"a": "a.example.com:51820",
			"b": "b.example.com:51820",
			"c": "c.example.com:51820",
		},
	}
	tg := &Tunnelguard{wg: driver}

	tg.conditionallyResetPeers(context.Background())

	if len(driver.resets) != 3 {
		t.Fatalf("resets = %d, want 3", len(driver.resets))
	}
	if driver.tunnelChecks != 1 || driver.startCalls != 1 {
		t.Errorf("IsTunnelUp calls = %d, StartTunnel calls = %d, want 1 each", driver.tunnelChecks, driver.startCalls)
	}
	if got := metrics.ErrorsTotal["reset_peer"]; got != 3 {
		t.Errorf("ErrorsTotal[reset_peer] = %d, want 3", got)
	}
}

func TestConditionallyResetPeers_CancelledContextIsNotAnError(t *testing.T) {
	resetMetrics(t)
	driver := &fakeDriver{blockGetPeers: true, tunnelUp: false}
	tg := &Tunnelguard{wg: driver}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tg.conditionallyResetPeers(ctx)

	if len(metrics.ErrorsTotal) != 0 {
		t.Errorf("errors counted during shutdown: %v", metrics.ErrorsTotal)
	}
	if driver.tunnelChecks != 0 || driver.startCalls != 0 {
		t.Errorf("tunnel touched during shutdown: %d checks, %d starts", driver.tunnelChecks, driver.startCalls)
	}
}

func TestLoop_ShutdownInterruptsBlockedDriverCall(t *testing.T) {
	resetMetrics(t)
	driver := &fakeDriver{blockGetPeers: true, getPeersStarted: make(chan struct{})}
	tg := &Tunnelguard{wg: driver}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wg := &sync.WaitGroup{}
	wg.Add(1)
	done := make(chan struct{})
	go func() {
		tg.Loop(ctx, wg)
		close(done)
	}()

	select {
	case <-driver.getPeersStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("Loop never called GetPeers")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Loop did not return while a driver call was blocked")
	}
	wg.Wait()
}

func TestConditionallyResetPeers_PrunesMetricsOfRemovedPeers(t *testing.T) {
	resetMetrics(t)
	driver := &fakeDriver{
		tunnelUp: true,
		peers: map[string]Peer{
			"kept":    {PublicKey: "kept"},
			"removed": {PublicKey: "removed"},
		},
		endpoints: map[string]string{
			"kept":    "kept.example.com:51820",
			"removed": "removed.example.com:51820",
		},
	}
	tg := &Tunnelguard{wg: driver}

	tg.conditionallyResetPeers(context.Background())
	for _, key := range []string{"kept", "removed"} {
		if metrics.LatestHandshakeTimestamp[key] == nil || metrics.PeerResets[key] == nil {
			t.Fatalf("expected metrics for peer %q after first run", key)
		}
	}

	delete(driver.peers, "removed")
	tg.conditionallyResetPeers(context.Background())

	if metrics.LatestHandshakeTimestamp["removed"] != nil || metrics.PeerResets["removed"] != nil {
		t.Error("metrics of removed peer were not pruned")
	}
	if metrics.LatestHandshakeTimestamp["kept"] == nil || metrics.PeerResets["kept"] == nil {
		t.Error("metrics of remaining peer were pruned")
	}

	// A failed read must not wipe the metrics.
	driver.getPeersErr = errors.New("boom")
	tg.conditionallyResetPeers(context.Background())
	if metrics.LatestHandshakeTimestamp["kept"] == nil {
		t.Error("metrics pruned after GetPeers failed")
	}
}
