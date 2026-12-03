package main

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testTimeout = 3 * time.Minute

var testNow = time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)

func seenAgo(key string, ago time.Duration) Peer {
	hs := testNow.Add(-ago)
	return Peer{PublicKey: key, HandshakeLastSeen: &hs, Endpoint: "bla:51942"}
}

func neverSeen(key string) Peer {
	return Peer{PublicKey: key, Endpoint: "bla:51942"}
}

func peerKeys(peers []Peer) []string {
	out := make([]string, 0, len(peers))
	for _, p := range peers {
		out = append(out, p.PublicKey)
	}
	return out
}

func assertKeys(t *testing.T, got []Peer, want []string) {
	t.Helper()
	gotKeys := peerKeys(got)
	if len(gotKeys) != len(want) {
		t.Fatalf("stale peers = %v, want %v", gotKeys, want)
	}
	for i := range want {
		if gotKeys[i] != want[i] {
			t.Fatalf("stale peers = %v, want %v", gotKeys, want)
		}
	}
}

func TestEvaluatePeers(t *testing.T) {
	tests := []struct {
		name       string
		peers      map[string]Peer
		wantStale  []string
		wantMaxAge time.Duration
	}{
		{
			name: "no peers",
		},
		{
			name:       "all fresh",
			peers:      map[string]Peer{"a": seenAgo("a", 10*time.Second), "b": seenAgo("b", time.Minute)},
			wantMaxAge: time.Minute,
		},
		{
			name:       "one stale among fresh",
			peers:      map[string]Peer{"a": seenAgo("a", 10*time.Second), "b": seenAgo("b", 5*time.Minute)},
			wantStale:  []string{"b"},
			wantMaxAge: 5 * time.Minute,
		},
		{
			name:       "exactly at timeout is stale",
			peers:      map[string]Peer{"a": seenAgo("a", testTimeout)},
			wantStale:  []string{"a"},
			wantMaxAge: testTimeout,
		},
		{
			name:       "one tick under timeout is fresh",
			peers:      map[string]Peer{"a": seenAgo("a", testTimeout-time.Nanosecond)},
			wantMaxAge: testTimeout - time.Nanosecond,
		},
		{
			name:       "never-seen peer is maximally stale",
			peers:      map[string]Peer{"c": neverSeen("c")},
			wantStale:  []string{"c"},
			wantMaxAge: testTimeout,
		},
		{
			// regression: the never-seen peer used to be skipped entirely,
			// so maxAge stayed near zero and it was never reset.
			name:       "never-seen peer alongside fresh peers",
			peers:      map[string]Peer{"a": seenAgo("a", time.Second), "b": seenAgo("b", 2*time.Second), "c": neverSeen("c")},
			wantStale:  []string{"c"},
			wantMaxAge: testTimeout,
		},
		{
			name:       "handshake in the future does not go negative",
			peers:      map[string]Peer{"a": seenAgo("a", -time.Minute)},
			wantMaxAge: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ev := getPeersToReset(tc.peers, testNow, testTimeout)
			assertKeys(t, ev.Stale, tc.wantStale)
			if ev.MaxAge != tc.wantMaxAge {
				t.Errorf("MaxAge = %v, want %v", ev.MaxAge, tc.wantMaxAge)
			}
		})
	}
}

func TestNextWaitSeconds(t *testing.T) {
	tests := []struct {
		name   string
		maxAge time.Duration
		want   float64
	}{
		{"nothing seen yet", 0, testTimeout.Seconds() + 1},
		{"halfway", 90 * time.Second, 91},
		{"at timeout falls back to default", testTimeout, defaultWaitSeconds},
		{"past timeout falls back to default", 10 * testTimeout, defaultWaitSeconds},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := nextWaitSeconds(tc.maxAge, testTimeout); got != tc.want {
				t.Errorf("nextWaitSeconds(%v) = %v, want %v", tc.maxAge, got, tc.want)
			}
		})
	}
}

func Test_isResettableEndpoint(t *testing.T) {
	type args struct {
		endpoint string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "ipv4",
			args: args{
				endpoint: "1.1.1.1:443",
			},
			want: false,
		},
		{
			name: "ipv4, missing port",
			args: args{
				endpoint: "1.1.1.1",
			},
			want: false,
		},
		{
			name: "invalid ipv4",
			args: args{
				endpoint: "999.999.999.999:443",
			},
			want: false,
		},
		{
			name: "ipv6",
			args: args{
				endpoint: "[2001:0db8:85a3:0000:0000:8a2e:0370:7334]:443",
			},
			want: false,
		},
		{
			name: "ipv6, missing port",
			args: args{
				endpoint: "[2001:0db8:85a3:0000:0000:8a2e:0370:7334]",
			},
			want: false,
		},
		{
			name: "invalid ipv6",
			args: args{
				endpoint: "[g3::1]:443",
			},
			want: false,
		},
		{
			name: "hostname",
			args: args{
				endpoint: "my-endpoint:443",
			},
			want: true,
		},
		{
			name: "invalid format",
			args: args{
				endpoint: "my-endpoint",
			},
			want: false,
		},
		{
			name: "fqdn",
			args: args{
				endpoint: "vpn.example.com:51820",
			},
			want: true,
		},
		{
			name: "fqdn with trailing dot",
			args: args{
				endpoint: "vpn.example.com.:51820",
			},
			want: true,
		},
		{
			name: "empty label",
			args: args{
				endpoint: "vpn..example.com:51820",
			},
			want: false,
		},
		{
			name: "label starting with hyphen",
			args: args{
				endpoint: "-vpn.example.com:51820",
			},
			want: false,
		},
		{
			name: "label too long",
			args: args{
				endpoint: strings.Repeat("a", 64) + ".example.com:51820",
			},
			want: false,
		},
		{
			name: "underscore",
			args: args{
				endpoint: "my_endpoint.example.com:51820",
			},
			want: false,
		},
		{
			name: "invalid port",
			args: args{
				endpoint: "vpn.example.com:99999",
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isResettableEndpoint(tt.args.endpoint)
			if got != tt.want {
				t.Errorf("isDnsEndpoint() got = %v, want %v", got, tt.want)
			}
		})
	}
}

// captureLogs redirects the default slog logger into a buffer for the
// duration of the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func TestDumpMetrics_WarnsOncePerFailureStreak(t *testing.T) {
	logs := captureLogs(t)

	dir := t.TempDir()
	writer, err := NewMetricsWriter(filepath.Join(dir, "missing", "tunnelguard.prom"))
	if err != nil {
		t.Fatal(err)
	}
	tg := &Tunnelguard{metricsWriter: writer}

	for range 3 {
		tg.dumpMetrics()
	}
	if got := strings.Count(logs.String(), "can not write metrics data"); got != 1 {
		t.Fatalf("warning logged %d times during failure streak, want 1\n%s", got, logs)
	}

	// Recover, then fail again: a new failure streak must warn again.
	writer.metricsFile = filepath.Join(dir, "tunnelguard.prom")
	tg.dumpMetrics()
	writer.metricsFile = filepath.Join(dir, "missing", "tunnelguard.prom")
	tg.dumpMetrics()

	if got := strings.Count(logs.String(), "can not write metrics data"); got != 2 {
		t.Fatalf("warning logged %d times after recovery and new failure, want 2\n%s", got, logs)
	}
}

func TestDumpMetrics_NilWriter(t *testing.T) {
	tg := &Tunnelguard{}
	tg.dumpMetrics() // must not panic
}
