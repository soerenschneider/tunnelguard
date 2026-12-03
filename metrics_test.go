package main

import (
	"bytes"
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
