package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

type fakeHandshakeProvider struct {
	out []byte
	err error
}

func (f fakeHandshakeProvider) GetHandshakeData(_ context.Context) ([]byte, error) {
	return f.out, f.err
}

func TestGetPeers(t *testing.T) {
	const (
		keyA = "g5MCSkWzApMkKxUr4KXJ6bQpgGcJnEUsrU80658tEww="
		keyB = "+M8GnUBdLQSnCdgdCsX8ufS8H+6pw/IlG+L+0IGGjGc="
		keyC = "Fpmri35N3j6xe44PX7DI/YWNF0mLCL/FF7jWXmeiDl8="
	)

	tests := []struct {
		name    string
		out     string
		err     error
		want    map[string]int64 // public key -> handshake unix time; 0 means never
		wantErr bool
	}{
		{
			name: "three peers, one never handshaked",
			out: keyA + "\t1788522801\n" +
				keyB + "\t1788522878\n" +
				keyC + "\t0\n",
			want: map[string]int64{
				keyA: 1788522801,
				keyB: 1788522878,
				keyC: 0,
			},
		},
		{
			name: "no trailing newline",
			out:  "aaa=\t1788522801",
			want: map[string]int64{"aaa=": 1788522801},
		},
		{
			name: "blank lines skipped",
			out:  "\naaa=\t1788522801\n\n\nbbb=\t0\n",
			want: map[string]int64{"aaa=": 1788522801, "bbb=": 0},
		},
		{
			name: "no peers configured",
			out:  "",
			want: map[string]int64{},
		},
		{
			name: "unparsable line skipped, other peers kept",
			out:  keyA + "\t1700000000\naaa=\tnot-a-number\n" + keyB + "\t0\n",
			want: map[string]int64{
				keyA: 1700000000,
				keyB: 0,
			},
		},
		{
			name:    "provider failure propagates",
			err:     errors.New("wg: interface not found"),
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := &WgCli{handshakeProvider: fakeHandshakeProvider{out: []byte(tc.out), err: tc.err}}

			peers, err := w.GetPeers(context.Background())
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(peers) != len(tc.want) {
				t.Errorf("got %d peers, want %d", len(peers), len(tc.want))
			}

			for key, ts := range tc.want {
				peer, ok := peers[key]
				if !ok {
					t.Errorf("peer %s missing from result", key)
					continue
				}
				if peer.PublicKey != key {
					t.Errorf("peer %s: PublicKey = %q, want %q", key, peer.PublicKey, key)
				}

				want := time.Unix(ts, 0)
				switch {
				case ts == 0 && peer.HandshakeLastSeen != nil:
					t.Errorf("peer %s: HandshakeLastSeen = %v, want nil", key, *peer.HandshakeLastSeen)
				case ts != 0 && peer.HandshakeLastSeen == nil:
					t.Errorf("peer %s: HandshakeLastSeen = nil, want %v", key, want)
				case ts != 0 && !peer.HandshakeLastSeen.Equal(want):
					t.Errorf("peer %s: HandshakeLastSeen = %v, want %v", key, *peer.HandshakeLastSeen, want)
				}
			}

			for key := range peers {
				if _, ok := tc.want[key]; !ok {
					t.Errorf("unexpected peer %s in result", key)
				}
			}
		})
	}
}

func Test_parseConfig(t *testing.T) {
	type args struct {
		filename string
	}
	tests := []struct {
		name    string
		args    args
		want    map[string]string
		wantErr bool
	}{
		{
			name: "happy path",
			args: args{
				filename: "examples/wg0.conf",
			},
			want: map[string]string{
				"your_public_key_here":   "10.15.1.1:51820",
				"another_public_key":     "10.15.1.2:51820",
				"yet_another_public_key": "",
			},
			wantErr: false,
		},
		{
			name: "more complete example",
			args: args{
				filename: "examples/wg1.conf",
			},
			want: map[string]string{
				"pub_a": "8.8.8.8:5555",
				"pub_b": "1.1.1.1:443",
				"pub_c": "this.is.host:12686",
				"pub_d": "",
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseWireguardConfig(tt.args.filename)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseWireguardConfig() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseWireguardConfig() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWgCli_AttachEndpoints(t *testing.T) {
	type fields struct {
		interfaceName     string
		configFile        string
		handshakeProvider HandshakeData
	}
	type args struct {
		peers map[string]Peer
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		want    map[string]Peer
		wantErr bool
	}{
		{
			name: "",
			fields: fields{
				interfaceName:     "wg0",
				configFile:        "examples/wg0.conf",
				handshakeProvider: nil,
			},
			args: args{
				peers: map[string]Peer{
					"your_public_key_here": {
						PublicKey:         "your_public_key_here",
						HandshakeLastSeen: nil,
					},
					"another_public_key": {
						PublicKey:         "your_public_key_here",
						HandshakeLastSeen: nil,
					},
					"yet_another_public_key": {
						PublicKey:         "your_public_key_here",
						HandshakeLastSeen: nil,
					},
				},
			},
			want: map[string]Peer{
				"your_public_key_here": {
					PublicKey:         "your_public_key_here",
					HandshakeLastSeen: nil,
					Endpoint:          "10.15.1.1:51820",
				},
				"another_public_key": {
					PublicKey:         "your_public_key_here",
					HandshakeLastSeen: nil,
					Endpoint:          "10.15.1.2:51820",
				},
				"yet_another_public_key": {
					PublicKey:         "your_public_key_here",
					HandshakeLastSeen: nil,
				},
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &WgCli{
				interfaceName:     tt.fields.interfaceName,
				configFile:        tt.fields.configFile,
				handshakeProvider: tt.fields.handshakeProvider,
			}
			got, err := w.AttachEndpoints(tt.args.peers)
			if (err != nil) != tt.wantErr {
				t.Errorf("AttachEndpoints() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("AttachEndpoints() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRunCmd_Timeout(t *testing.T) {
	start := time.Now()
	_, err := runCmd(context.Background(), 100*time.Millisecond, "sleep", "10")
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("runCmd did not honor timeout, took %s", elapsed)
	}
}

func TestRunCmd_IncludesStderr(t *testing.T) {
	_, err := runCmd(context.Background(), 5*time.Second, "sh", "-c", "echo boom >&2; exit 3")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("expected error containing stderr, got %v", err)
	}
}

func TestHasInterface(t *testing.T) {
	tests := []struct {
		name   string
		output string
		iface  string
		want   bool
	}{
		{"exact match", "wg0\n", "wg0", true},
		{"one of several", "wg1 wg0 wg2\n", "wg0", true},
		{"prefix of other interface", "wg01 wg0-backup\n", "wg0", false},
		{"case sensitive", "WG0\n", "wg0", false},
		{"no interfaces", "\n", "wg0", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasInterface([]byte(tt.output), tt.iface); got != tt.want {
				t.Errorf("hasInterface(%q, %q) = %v, want %v", tt.output, tt.iface, got, tt.want)
			}
		})
	}
}

func TestParseWireguardConfig_CommentsAndCase(t *testing.T) {
	const conf = `[Interface]
PrivateKey = priv # interface comment
ListenPort = 51820

[Peer] # home router
PublicKey = pub_a # trailing comment
Endpoint = vpn.example.com:51820 # home
AllowedIPs = 10.0.0.2/32

# [Peer] commented out section header must not start a new peer
# PublicKey = pub_ignored

[peer]
publickey = pub_b
ENDPOINT = other.example.com:443

[Peer]
PublicKey = pub_c
#Endpoint = disabled.example.com:51820
`
	file := filepath.Join(t.TempDir(), "wg.conf")
	if err := os.WriteFile(file, []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := parseWireguardConfig(file)
	if err != nil {
		t.Fatalf("parseWireguardConfig() error = %v", err)
	}

	want := map[string]string{
		"pub_a": "vpn.example.com:51820",
		"pub_b": "other.example.com:443",
		"pub_c": "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseWireguardConfig() = %v, want %v", got, want)
	}
	if !isResettableEndpoint(got["pub_a"]) {
		t.Errorf("endpoint with trailing comment should be resettable, got %q", got["pub_a"])
	}
}

func TestNewWgCli(t *testing.T) {
	dir := t.TempDir()
	unreadable := filepath.Join(dir, "unreadable.conf")
	if err := os.WriteFile(unreadable, []byte("[Peer]\n"), 0o000); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		iface      string
		configFile string
		wantErr    bool
	}{
		{"valid", "wg0", "examples/wg0.conf", false},
		{"empty interface", "", "examples/wg0.conf", true},
		{"empty config file", "wg0", "", true},
		{"missing config file", "wg0", filepath.Join(dir, "missing.conf"), true},
		{"config file is a directory", "wg0", dir, true},
	}
	if os.Geteuid() != 0 { // root can read files regardless of permissions
		tests = append(tests, struct {
			name       string
			iface      string
			configFile string
			wantErr    bool
		}{"unreadable config file", "wg0", unreadable, true})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewWgCli(tt.iface, tt.configFile)
			if (err != nil) != tt.wantErr {
				t.Errorf("NewWgCli() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckRequiredBinaries(t *testing.T) {
	lookPath := func(available ...string) func(string) (string, error) {
		return func(bin string) (string, error) {
			if slices.Contains(available, bin) {
				return "/usr/bin/" + bin, nil
			}
			return "", errors.New("not found")
		}
	}

	if err := checkRequiredBinaries(lookPath("wg", "wg-quick")); err != nil {
		t.Errorf("all binaries present: error = %v", err)
	}

	err := checkRequiredBinaries(lookPath("wg"))
	if err == nil || !strings.Contains(err.Error(), "wg-quick") {
		t.Errorf("wg-quick missing: error = %v, want error naming wg-quick", err)
	}

	err = checkRequiredBinaries(lookPath())
	if err == nil || !strings.Contains(err.Error(), "wg, wg-quick") {
		t.Errorf("both missing: error = %v, want error naming both", err)
	}
}

func TestRunCmd_ParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := runCmd(ctx, time.Minute, "sleep", "10")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runCmd() error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("runCmd did not stop on cancellation, took %s", elapsed)
	}
}
