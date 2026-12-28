package ports

import (
	"testing"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

func TestParseSS(t *testing.T) {
	sample := `
udp   UNCONN 0      0            127.0.0.53%lo:53           0.0.0.0:*    users:(("systemd-resolve",pid=812,fd=12))
tcp   LISTEN 0      4096             127.0.0.1:5432         0.0.0.0:*    users:(("postgres",pid=1450,fd=6))
tcp   LISTEN 0      511                0.0.0.0:3000         0.0.0.0:*    users:(("node",pid=9001,fd=21),("node",pid=9002,fd=22))
tcp   LISTEN 0      511                   [::]:5173            [::]:*    users:(("vite",pid=9120,fd=18))
tcp   LISTEN 0      128                0.0.0.0:22           0.0.0.0:*
tcp   ESTAB  0      0                127.0.0.1:5432       127.0.0.1:49999 users:(("postgres",pid=1450,fd=9))
`
	entries := ParseSS(sample)
	if len(entries) != 5 {
		t.Fatalf("expected 5 listening entries, got %d: %+v", len(entries), entries)
	}

	// Verify IPv6 interface zone stripped on UDP 53.
	if entries[0].Port != 53 || entries[0].Protocol != model.ProtoUDP || entries[0].Address != "127.0.0.53" {
		t.Errorf("unexpected first entry: %+v", entries[0])
	}
	if entries[0].Process.PID != 812 || entries[0].Process.Name != "systemd-resolve" {
		t.Errorf("unexpected first process: %+v", entries[0].Process)
	}

	// Verify multiple PIDs captured on node 3000.
	if entries[2].Port != 3000 || entries[2].Process.PID != 9001 || len(entries[2].ExtraPIDs) != 1 || entries[2].ExtraPIDs[0] != 9002 {
		t.Errorf("unexpected node entry: %+v", entries[2])
	}

	// Verify IPv6 brackets stripped.
	if entries[3].Port != 5173 || entries[3].Address != "::" || !entries[3].IsWildcard() {
		t.Errorf("unexpected IPv6 entry: %+v", entries[3])
	}

	// Verify unprivileged socket without users:(...) marked unknown.
	if entries[4].Port != 22 || !entries[4].Process.Unknown || entries[4].Process.PID != 0 {
		t.Errorf("unexpected ssh entry: %+v", entries[4])
	}
}

func TestParseHostPort(t *testing.T) {
	cases := []struct {
		in   string
		addr string
		port int
		ok   bool
	}{
		{"127.0.0.1:3000", "127.0.0.1", 3000, true},
		{"[::]:8080", "::", 8080, true},
		{"[fe80::1%eth0]:53", "fe80::1", 53, true},
		{"*:443", "*", 443, true},
		{"127.0.0.1:*", "", 0, false},
		{"invalid", "", 0, false},
	}
	for _, tc := range cases {
		addr, port, ok := parseHostPort(tc.in)
		if ok != tc.ok || addr != tc.addr || port != tc.port {
			t.Errorf("parseHostPort(%q) = (%q, %d, %v), want (%q, %d, %v)",
				tc.in, addr, port, ok, tc.addr, tc.port, tc.ok)
		}
	}
}
