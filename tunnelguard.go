package main

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	handshakeTimeout   = 180 * time.Second
	defaultWaitSeconds = 30

	// A peer that stays stale is reset again after resetBackoffBase, then
	// with exponentially growing gaps up to resetBackoffMax. This keeps a
	// permanently offline peer from being re-resolved every 30s forever.
	resetBackoffBase = defaultWaitSeconds * time.Second
	resetBackoffMax  = 8 * time.Minute
)

// hostnameLabelRegex matches a single RFC 1123 DNS label (max. 63 chars).
var hostnameLabelRegex = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

type WireguardDriver interface {
	GetPeers(ctx context.Context) (map[string]Peer, error)
	ResetPeer(ctx context.Context, publicKey string, endpoint string) error
	AttachEndpoints(peers map[string]Peer) (map[string]Peer, error)
	StartTunnel(ctx context.Context) error
	IsTunnelUp(ctx context.Context) (bool, error)
}

type WgConfig struct {
	Peers []Peer `toml:"Peer"`
}

type Peer struct {
	PublicKey         string
	HandshakeLastSeen *time.Time
	Endpoint          string
}

type peerEvaluation struct {
	Stale  []Peer
	MaxAge time.Duration
}

type Tunnelguard struct {
	wg            WireguardDriver
	peerNames     map[string]string
	once          sync.Once
	metricsWriter *MetricsWriter

	metricsWriteFailing bool

	// resetBackoff tracks consecutive resets of peers that stay stale.
	resetBackoff map[string]*resetState
	// now returns the current time; nil means time.Now. Overridden in tests.
	now func() time.Time
}

type resetState struct {
	attempts    int
	nextAttempt time.Time
}

func (t *Tunnelguard) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

// resetBackoffDelay returns how long to wait after the given number of
// consecutive resets before trying again.
func resetBackoffDelay(attempts int) time.Duration {
	delay := resetBackoffBase
	for i := 1; i < attempts && delay < resetBackoffMax; i++ {
		delay *= 2
	}
	return min(delay, resetBackoffMax)
}

// resetDue reports whether a stale peer may be reset now.
func (t *Tunnelguard) resetDue(publicKey string, now time.Time) bool {
	state, ok := t.resetBackoff[publicKey]
	return !ok || !now.Before(state.nextAttempt)
}

func (t *Tunnelguard) recordReset(publicKey string, now time.Time) {
	if t.resetBackoff == nil {
		t.resetBackoff = make(map[string]*resetState)
	}
	state, ok := t.resetBackoff[publicKey]
	if !ok {
		state = &resetState{}
		t.resetBackoff[publicKey] = state
	}
	state.attempts++
	state.nextAttempt = now.Add(resetBackoffDelay(state.attempts))
}

// pruneResetBackoff forgets peers that are no longer stale, so a peer that
// recovered and later goes stale again is reset immediately.
func (t *Tunnelguard) pruneResetBackoff(stale []Peer) {
	for publicKey := range t.resetBackoff {
		if !slices.ContainsFunc(stale, func(p Peer) bool { return p.PublicKey == publicKey }) {
			delete(t.resetBackoff, publicKey)
		}
	}
}

func (t *Tunnelguard) Loop(ctx context.Context, wg *sync.WaitGroup) {
	t.once.Do(func() {
		defer wg.Done()

		maxHandshakeAge := t.conditionallyResetPeers(ctx)
		delay := time.Second * time.Duration(maxHandshakeAge)
		// Write right away instead of after the first delay (up to ~3 min),
		// so the heartbeat isn't stale after a restart.
		t.dumpMetrics()

		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
				maxHandshakeAge := t.conditionallyResetPeers(ctx)
				delay = time.Second * time.Duration(maxHandshakeAge)
				t.dumpMetrics()
			}
		}
	})
}

// dumpMetrics writes the metrics file, logging a failure only once until a
// write succeeds again, so a persistent problem doesn't flood the logs.
func (t *Tunnelguard) dumpMetrics() {
	if t.metricsWriter == nil {
		return
	}

	if err := t.metricsWriter.Dump(); err != nil {
		if !t.metricsWriteFailing {
			slog.Warn("can not write metrics data", "err", err)
		}
		t.metricsWriteFailing = true
		return
	}

	if t.metricsWriteFailing {
		slog.Info("writing metrics data succeeded again")
	}
	t.metricsWriteFailing = false
}

func (t *Tunnelguard) conditionallyFixTunnel(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	connected, err := t.wg.IsTunnelUp(ctx)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		slog.Error("error while checking if tunnel is up", "error", err)
	} else if connected {
		return
	}

	slog.Warn("Tunnel appears to be down, trying to start tunnel")
	if err := t.wg.StartTunnel(ctx); err != nil {
		slog.Error("starting tunnel failed", "error", err)
	}
}

func getPeersToReset(peers map[string]Peer, now time.Time, timeout time.Duration) peerEvaluation {
	var ev peerEvaluation

	for _, peer := range peers {
		if !isResettableEndpoint(peer.Endpoint) {
			slog.Debug("peer is not resettable", "pub_key", peer.PublicKey)
			continue
		}

		age := timeout // never handshaked == maximally stale
		if peer.HandshakeLastSeen != nil {
			age = now.Sub(*peer.HandshakeLastSeen)
		}
		if age > ev.MaxAge {
			ev.MaxAge = age
		}
		if age >= timeout {
			ev.Stale = append(ev.Stale, peer)
		}
	}

	return ev
}

func nextWaitSeconds(maxAge, timeout time.Duration) float64 {
	if wait := timeout - maxAge; wait > 0 {
		return wait.Seconds() + 1
	}
	return defaultWaitSeconds
}

func (t *Tunnelguard) conditionallyResetPeers(ctx context.Context) float64 {
	metrics.Heartbeat = time.Now().Unix()

	peers, err := t.wg.GetPeers(ctx)
	if ctx.Err() != nil {
		// Shutting down; a failure caused by the cancellation isn't an error.
		return defaultWaitSeconds
	}
	if err != nil {
		slog.Error("can't get WireGuard peers", "error", err)
		t.conditionallyFixTunnel(ctx)
		metrics.ErrorsTotal["get_peers"]++
		return defaultWaitSeconds
	}

	peers, err = t.wg.AttachEndpoints(peers)
	if err != nil {
		metrics.ErrorsTotal["get_endpoint"]++
		slog.Error("could not get endpoints", "err", err)

		t.conditionallyFixTunnel(ctx)
		return defaultWaitSeconds
	}

	now := t.clock()
	stalePeers := getPeersToReset(peers, now, handshakeTimeout)
	t.pruneResetBackoff(stalePeers.Stale)

	resetFailed := false
	for _, peer := range stalePeers.Stale {
		if ctx.Err() != nil {
			return defaultWaitSeconds
		}
		if !t.resetDue(peer.PublicKey, now) {
			slog.Debug("peer still stale, backing off before next reset", "pub_key", peer.PublicKey,
				"next_attempt", t.resetBackoff[peer.PublicKey].nextAttempt)
			continue
		}

		slog.Info("resetting stale peer", "peer", peer.PublicKey, "never_seen", peer.HandshakeLastSeen == nil)
		if err := t.resetPeer(ctx, peer); err != nil {
			resetFailed = true
		}
		t.recordReset(peer.PublicKey, now)
	}

	// Check the tunnel once per tick, not once per failed peer.
	if resetFailed {
		t.conditionallyFixTunnel(ctx)
	}

	t.exportHandshakeMetrics(peers)

	return nextWaitSeconds(stalePeers.MaxAge, handshakeTimeout)
}

func (t *Tunnelguard) exportHandshakeMetrics(peers map[string]Peer) {
	// Drop series of peers that are no longer configured on the interface,
	// so alerts don't keep firing on their last, ever-aging handshake.
	for publicKey := range metrics.LatestHandshakeTimestamp {
		if _, ok := peers[publicKey]; !ok {
			delete(metrics.LatestHandshakeTimestamp, publicKey)
		}
	}
	for publicKey := range metrics.PeerResets {
		if _, ok := peers[publicKey]; !ok {
			delete(metrics.PeerResets, publicKey)
		}
	}

	for _, peer := range peers {
		var ts int64
		if peer.HandshakeLastSeen != nil {
			ts = peer.HandshakeLastSeen.Unix()
		}

		if metrics.LatestHandshakeTimestamp[peer.PublicKey] == nil {
			metrics.LatestHandshakeTimestamp[peer.PublicKey] = &peerMetricValue{}
		}
		metrics.LatestHandshakeTimestamp[peer.PublicKey].Value = ts
		metrics.LatestHandshakeTimestamp[peer.PublicKey].PeerName = t.peerNames[peer.PublicKey]
		metrics.LatestHandshakeTimestamp[peer.PublicKey].Resettable = isResettableEndpoint(peer.Endpoint)
	}
}

func (t *Tunnelguard) resetPeer(ctx context.Context, peer Peer) error {
	if metrics.PeerResets[peer.PublicKey] == nil {
		metrics.PeerResets[peer.PublicKey] = &peerMetricValue{}
	}
	metrics.PeerResets[peer.PublicKey].Value = metrics.PeerResets[peer.PublicKey].Value + 1
	metrics.PeerResets[peer.PublicKey].PeerName = t.peerNames[peer.PublicKey]
	slog.Info("resetting peer", "endpoint", peer.Endpoint, "pub_key", peer.PublicKey)
	if err := t.wg.ResetPeer(ctx, peer.PublicKey, peer.Endpoint); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		slog.Error("failed to reset peer", "error", err)
		metrics.ErrorsTotal["reset_peer"]++
		return err
	}
	return nil
}

// isResettableEndpoint reports whether a peer's endpoint is worth re-applying.
// Only hostnames are: re-resolving a literal address can't yield anything new,
// so resetting such a peer would just re-pin it to the same IP.
func isResettableEndpoint(endpoint string) bool {
	if strings.TrimSpace(endpoint) == "" {
		return false
	}

	host, port, err := net.SplitHostPort(endpoint)
	if err != nil || host == "" || port == "" {
		return false
	}

	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return false
	}

	// A literal IP (v4, v6, or zoned v6) has nothing to re-resolve.
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}

	return isValidHostname(host)
}

// isValidHostname reports whether host is a syntactically valid DNS name,
// either a single label ("my-endpoint") or fully qualified ("vpn.example.com",
// optionally with a trailing dot).
func isValidHostname(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return false
	}

	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !hostnameLabelRegex.MatchString(label) {
			return false
		}
	}

	// An all-numeric last label means this is a malformed IP address such
	// as 999.999.999.999, not a hostname.
	tld := labels[len(labels)-1]
	return strings.Trim(tld, "0123456789") != ""
}
