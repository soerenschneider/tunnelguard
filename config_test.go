package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestReadConfig(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantErr     string
		wantIface   string
		wantMetrics string
	}{
		{
			name:        "defaults are kept for missing keys",
			content:     `{"peer_names": {"key": "name"}}`,
			wantIface:   defaultWireguardInterface,
			wantMetrics: defaultMetricsFile,
		},
		{
			name:        "all keys",
			content:     `{"wg_interface_name": "wg1", "wg_config_file": "/etc/wireguard/wg1.conf", "metrics_file": ""}`,
			wantIface:   "wg1",
			wantMetrics: "",
		},
		{
			name:    "unknown key",
			content: `{"wg_interfce_name": "wg1"}`,
			wantErr: `unknown field "wg_interfce_name"`,
		},
		{
			name:    "renamed key gets a helpful error",
			content: `{"pubkey_dict": {"key": "name"}}`,
			wantErr: `renamed to "peer_names"`,
		},
		{
			name:    "malformed json",
			content: `{"wg_interface_name": `,
			wantErr: "could not parse config file",
		},
		{
			name:    "interface name too long",
			content: `{"wg_interface_name": "wg0123456789abcdef"}`,
			wantErr: "invalid wg_interface_name",
		},
		{
			name:    "interface name with invalid characters",
			content: `{"wg_interface_name": "wg0; rm -rf /"}`,
			wantErr: "invalid wg_interface_name",
		},
		{
			name:    "empty wireguard config file",
			content: `{"wg_config_file": ""}`,
			wantErr: "wg_config_file must not be empty",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf, err := readConfig(writeConfig(t, tt.content))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("readConfig() error = %v, want error containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("readConfig() error = %v", err)
			}
			if conf.Interface != tt.wantIface || conf.MetricsFile != tt.wantMetrics {
				t.Errorf("readConfig() = %+v, want interface %q, metrics file %q", conf, tt.wantIface, tt.wantMetrics)
			}
		})
	}
}

func TestReadConfig_NoFileUsesDefaults(t *testing.T) {
	conf, err := readConfig("")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*conf, getDefault()) {
		t.Errorf("readConfig(\"\") = %+v, want defaults", conf)
	}
}
