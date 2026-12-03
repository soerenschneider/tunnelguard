package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// requiredBinaries are the external commands WgCli shells out to.
var requiredBinaries = []string{"wg", "wg-quick"}

// checkRequiredBinaries verifies that all commands WgCli needs can be found,
// so a missing wireguard-tools install fails at startup instead of on every
// loop iteration.
func checkRequiredBinaries(lookPath func(string) (string, error)) error {
	var missing []string
	for _, bin := range requiredBinaries {
		if _, err := lookPath(bin); err != nil {
			missing = append(missing, bin)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("required commands not found in $PATH: %s (is wireguard-tools installed?)", strings.Join(missing, ", "))
	}
	return nil
}

type HandshakeData interface {
	GetHandshakeData(ctx context.Context) ([]byte, error)
}

type WgCli struct {
	interfaceName     string
	configFile        string
	handshakeProvider HandshakeData
}

func NewWgCli(interfaceName string, configFile string) (*WgCli, error) {
	if len(interfaceName) == 0 {
		return nil, errors.New("empty interface name provided")
	}

	if len(configFile) == 0 {
		return nil, errors.New("empty config file provided")
	}

	// Parse once up front so a missing, unreadable or broken config is
	// reported at startup rather than on every loop iteration.
	if _, err := parseWireguardConfig(configFile); err != nil {
		return nil, fmt.Errorf("invalid wireguard config file %q: %w", configFile, err)
	}

	return &WgCli{
		interfaceName: interfaceName,
		configFile:    configFile,
		handshakeProvider: &WgHandshakeDataCli{
			interfaceName: interfaceName,
		},
	}, nil
}

func (w *WgCli) StartTunnel(ctx context.Context) error {
	_, err := runCmd(ctx, wgQuickTimeout, "wg-quick", "up", w.interfaceName)
	return err
}

func (w *WgCli) IsTunnelUp(ctx context.Context) (bool, error) {
	out, err := runCmd(ctx, wgCmdTimeout, "wg", "show", "interfaces")
	if err != nil {
		return false, err
	}

	return hasInterface(out, w.interfaceName), nil
}

// hasInterface reports whether the whitespace-separated interface list printed
// by `wg show interfaces` contains exactly the given name. Interface names are
// case-sensitive on Linux, and a substring match would confuse wg0 with wg01.
func hasInterface(wgShowInterfacesOutput []byte, name string) bool {
	return slices.Contains(strings.Fields(string(wgShowInterfacesOutput)), name)
}

func (w *WgCli) ResetPeer(ctx context.Context, publicKey string, endpoint string) error {
	_, err := runCmd(ctx, wgCmdTimeout, "wg", "set", w.interfaceName, "peer", publicKey, "endpoint", endpoint)
	return err
}

func (w *WgCli) AttachEndpoints(peers map[string]Peer) (map[string]Peer, error) {
	endpoints, err := parseWireguardConfig(w.configFile)
	if err != nil {
		return nil, err
	}

	ret := make(map[string]Peer, len(peers))
	for pubKey, peer := range peers {
		peer.Endpoint = endpoints[pubKey]
		ret[pubKey] = peer
	}

	return ret, nil
}

func (w *WgCli) GetPeers(ctx context.Context) (map[string]Peer, error) {
	output, err := w.handshakeProvider.GetHandshakeData(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get WireGuard status: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	peers := make(map[string]Peer)

	for _, line := range lines {
		columns := strings.Fields(line)
		if len(columns) < 2 {
			continue
		}

		publicKey := columns[0]
		handshakeTimestamp, err := strconv.ParseInt(columns[1], 10, 64)
		if err != nil {
			// Don't let one odd line hide all other peers.
			slog.Warn("skipping unparsable line in wg output", "line", line, "err", err)
			continue
		}

		var handshakeLastSeen *time.Time
		if handshakeTimestamp != 0 {
			hs := time.Unix(handshakeTimestamp, 0)
			handshakeLastSeen = &hs
		}

		peers[publicKey] = Peer{
			PublicKey:         publicKey,
			HandshakeLastSeen: handshakeLastSeen,
		}
	}

	return peers, nil
}

type WgHandshakeDataCli struct {
	interfaceName string
}

func (w *WgHandshakeDataCli) GetHandshakeData(ctx context.Context) ([]byte, error) {
	return runCmd(ctx, wgCmdTimeout, "wg", "show", w.interfaceName, "latest-handshakes")
}

const (
	// wg resolves hostnames when setting an endpoint, so a broken resolver
	// can otherwise block the loop indefinitely.
	wgCmdTimeout = 30 * time.Second
	// wg-quick runs user-defined PreUp/PostUp hooks.
	wgQuickTimeout = 60 * time.Second
	// waitDelay bounds how long we wait for I/O after the process is killed,
	// e.g. when a hook spawned a child that still holds the output pipe.
	waitDelay = 5 * time.Second
)

// runCmd executes a command with a timeout and returns its stdout. The
// command is also killed when the parent ctx is cancelled, e.g. on shutdown.
// On failure the error includes stderr, so failures are diagnosable from the
// logs.
func runCmd(parent context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...) //#nosec:G204
	cmd.WaitDelay = waitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if parent.Err() != nil {
			return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), parent.Err())
		}
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s %s: timed out after %s", name, strings.Join(args, " "), timeout)
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
		}
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}

	return stdout.Bytes(), nil
}

func parseWireguardConfig(configFile string) (map[string]string, error) {
	file, err := os.Open(configFile)
	if err != nil {
		return nil, fmt.Errorf("failed to open configuration file: %w", err)
	}
	defer file.Close()

	peers := make(map[string]string)

	var currentSection string
	var publicKey, endpoint string

	flush := func() {
		if strings.EqualFold(currentSection, "Peer") && publicKey != "" {
			peers[publicKey] = endpoint
		}
		publicKey, endpoint = "", ""
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		// Like wg(8), treat everything after '#' as a comment, including
		// trailing comments such as "Endpoint = host:51820 # home".
		// '#' can't occur in keys or endpoints, so this is safe.
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)

		if line == "" {
			continue
		}

		// Handle section headers
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			currentSection = strings.TrimSpace(strings.Trim(line, "[]"))
			continue
		}

		// wg(8) matches section and key names case-insensitively.
		if !strings.EqualFold(currentSection, "Peer") {
			continue
		}

		// Handle key-value pairs
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue // Skip malformed lines
		}
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), `"`)

		switch {
		case strings.EqualFold(key, "PublicKey"):
			publicKey = value
		case strings.EqualFold(key, "Endpoint"):
			endpoint = value
		}
	}

	// Add the last peer if any
	flush()

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading configuration file: %w", err)
	}

	return peers, nil
}
