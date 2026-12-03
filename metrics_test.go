package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEscapeLabelValue(t *testing.T) {
	got := escapeLabelValue("a\"b\\c\nd")
	want := `a\"b\\c\nd`
	if got != want {
		t.Errorf("escapeLabelValue = %q, want %q", got, want)
	}
}

func TestRender_EscapesPeerNames(t *testing.T) {
	m := Metrics{
		Version:     map[string]string{"go": "1", "app": "dev"},
		ErrorsTotal: map[string]int64{},
		PeerResets: map[string]*peerMetricValue{
			"key": {Value: 1, PeerName: "evil\"\nname"},
		},
		LatestHandshakeTimestamp: map[string]*peerMetricValue{
			"key": {Value: 1, PeerName: "evil\"\nname"},
		},
	}
	var buf bytes.Buffer
	if err := m.Render(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, `peer_name="evil\"\nname"`) {
		t.Errorf("peer name not escaped in output:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "name\"") {
			t.Errorf("raw newline leaked into output: %q", line)
		}
	}
}

func TestMetricsWriterDump_WritesFileAndRemovesTemp(t *testing.T) {
	target := filepath.Join(t.TempDir(), "tunnelguard.prom")
	writer, err := NewMetricsWriter(target)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Dump(); err != nil {
		t.Fatalf("Dump() error = %v", err)
	}

	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "tunnelguard_heartbeat_timestamp_seconds") {
		t.Errorf("metrics file missing heartbeat:\n%s", data)
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file left behind, stat err = %v", err)
	}
}

func TestMetricsWriterDump_CleansUpTempOnFailure(t *testing.T) {
	// A directory at the target path makes the final rename fail.
	target := filepath.Join(t.TempDir(), "tunnelguard.prom")
	if err := os.MkdirAll(filepath.Join(target, "blocker"), 0o750); err != nil {
		t.Fatal(err)
	}
	writer, err := NewMetricsWriter(target)
	if err != nil {
		t.Fatal(err)
	}

	if err := writer.Dump(); err == nil {
		t.Fatal("Dump() succeeded, want error")
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file left behind after failure, stat err = %v", err)
	}
}

// TestRender_HelpAndTypeMatchSamples ensures every sample belongs to a metric
// family declared by the preceding HELP and TYPE lines.
func TestRender_HelpAndTypeMatchSamples(t *testing.T) {
	m := Metrics{
		Version:                  map[string]string{"go": "1", "app": "dev"},
		ErrorsTotal:              map[string]int64{"get_peers": 1},
		PeerResets:               map[string]*peerMetricValue{"key": {Value: 1}},
		LatestHandshakeTimestamp: map[string]*peerMetricValue{"key": {Value: 1}},
	}
	var buf bytes.Buffer
	if err := m.Render(&buf); err != nil {
		t.Fatal(err)
	}

	var help, typ string
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		fields := strings.Fields(line)
		switch {
		case strings.HasPrefix(line, "# HELP "):
			help = fields[2]
		case strings.HasPrefix(line, "# TYPE "):
			typ = fields[2]
			if typ != help {
				t.Errorf("TYPE %s does not match HELP %s", typ, help)
			}
		default:
			name := strings.SplitN(fields[0], "{", 2)[0]
			// Summaries expose _sum and _count samples under the family name.
			family := strings.TrimSuffix(strings.TrimSuffix(name, "_sum"), "_count")
			if name != typ && family != typ {
				t.Errorf("sample %s does not belong to declared metric %s", name, typ)
			}
		}
	}
}
