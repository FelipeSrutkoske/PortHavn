package ports

import (
	"testing"

	"gatewatch/internal/model"
)

func TestParseLsof(t *testing.T) {
	sample := `COMMAND   PID USER   FD   TYPE DEVICE SIZE/OFF NODE NAME
node     4210 flqs   21u  IPv4 123456      0t0  TCP 127.0.0.1:3000 (LISTEN)
node     4210 flqs   22u  IPv4 123457      0t0  TCP 127.0.0.1:3000->127.0.0.1:51000 (ESTABLISHED)
python3  5100 flqs    5u  IPv6 223456      0t0  UDP [::1]:8125
`
	entries := ParseLsof(sample)
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d: %+v", len(entries), entries)
	}
	if entries[0].Port != 3000 || entries[0].Protocol != model.ProtoTCP || entries[0].Process.PID != 4210 {
		t.Errorf("unexpected tcp entry: %+v", entries[0])
	}
	if entries[1].Port != 8125 || entries[1].Protocol != model.ProtoUDP || entries[1].Address != "::1" {
		t.Errorf("unexpected udp entry: %+v", entries[1])
	}
}

func TestParseDockerPS(t *testing.T) {
	sample := "abc123\tmy-postgres\tpostgres:16-alpine\tUp 2 hours\t0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp\tmyapp\tdb\n" +
		"def456\tredis-cache\tredis:7\tUp 10 minutes\t127.0.0.1:6379->6379/tcp, 5353/udp\tmyapp\tredis\n"

	m := ParseDockerPS(sample, "docker")
	pg := m["tcp:5432"]
	if pg == nil || pg.Name != "my-postgres" || pg.Project != "myapp" || pg.Service != "db" {
		t.Fatalf("unexpected postgres container: %+v", pg)
	}
	rd := m["tcp:6379"]
	if rd == nil || rd.Name != "redis-cache" || rd.Image != "redis:7" {
		t.Fatalf("unexpected redis container: %+v", rd)
	}
	if m["udp:5353"] != nil {
		t.Errorf("unpublished container port should not match")
	}
}
