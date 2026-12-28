package ports

import (
	"testing"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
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

func TestParseLsofConnectedUDPDoesNotMatchRemotePort(t *testing.T) {
	sample := `COMMAND   PID USER   FD   TYPE DEVICE SIZE/OFF NODE NAME
client4  6100 flqs   10u  IPv4 300001      0t0  UDP 127.0.0.1:54000->127.0.0.1:53
client6  6101 flqs   11u  IPv6 300002      0t0  UDP [::1]:54001->[2001:4860:4860::8888]:53
clientZ  6102 flqs   12u  IPv6 300003      0t0  UDP [fe80::1%en0]:54002->[fe80::2%en0]:53
`
	entries := ParseLsof(sample)
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d: %+v", len(entries), entries)
	}
	if matches := FindByPort(entries, 53, model.ProtoUDP); len(matches) != 0 {
		t.Fatalf("remote port 53 must not match local client sockets: %+v", matches)
	}
	if entries[0].Port != 54000 || entries[0].Address != "127.0.0.1" {
		t.Errorf("unexpected IPv4 UDP local endpoint: %+v", entries[0])
	}
	if entries[1].Port != 54001 || entries[1].Address != "::1" {
		t.Errorf("unexpected IPv6 UDP local endpoint: %+v", entries[1])
	}
	if entries[2].Port != 54002 || entries[2].Address != "fe80::1" {
		t.Errorf("unexpected zone-scoped IPv6 UDP local endpoint: %+v", entries[2])
	}
	if _, _, ok := parseHostPort("127.0.0.1:54000->127.0.0.1:53"); ok {
		t.Error("parseHostPort must reject unsplit local->remote endpoints")
	}
}

func TestParseDockerPS(t *testing.T) {
	sample := "abc123\tmy-postgres\tpostgres:16-alpine\tUp 2 hours\t0.0.0.0:5432->5432/tcp, [::]:5432->5432/tcp\tmyapp\tdb\n" +
		"def456\tredis-cache\tredis:7\tUp 10 minutes\t127.0.0.1:6379->6379/tcp, 5353/udp\tmyapp\tredis\n"

	m := ParseDockerPS(sample, "docker")
	pg, amb, _ := m.Resolve(model.ProtoTCP, "0.0.0.0", 5432)
	if amb || pg == nil || pg.Name != "my-postgres" || pg.Project != "myapp" || pg.Service != "db" {
		t.Fatalf("unexpected postgres container: match=%+v amb=%v", pg, amb)
	}
	pgV6, amb, _ := m.Resolve(model.ProtoTCP, "::", 5432)
	if amb || pgV6 == nil || pgV6.ID != "abc123" {
		t.Fatalf("same container dual-stack wildcard should resolve unambiguously: match=%+v amb=%v", pgV6, amb)
	}
	rd, amb, _ := m.Resolve(model.ProtoTCP, "127.0.0.1", 6379)
	if amb || rd == nil || rd.Name != "redis-cache" || rd.Image != "redis:7" {
		t.Fatalf("unexpected redis container: match=%+v amb=%v", rd, amb)
	}
	if c, _, _ := m.Resolve(model.ProtoUDP, "0.0.0.0", 5353); c != nil {
		t.Errorf("unpublished container port should not match")
	}
}

func TestDockerResolveDistinctIPsWildcardsAndAmbiguity(t *testing.T) {
	sample := "id-a\tcontainer-a\tnginx:1\tUp 1h\t127.0.0.1:8080->80/tcp\tproj\ta\n" +
		"id-b\tcontainer-b\tnginx:2\tUp 1h\t127.0.0.2:8080->80/tcp\tproj\tb\n" +
		"id-c\tcontainer-c\tapp:1\tUp 1h\t0.0.0.0:9090->90/tcp\tproj\tc\n" +
		"id-d\tcontainer-d\tapp:2\tUp 1h\t:::9090->90/tcp\tproj\td\n"

	m := ParseDockerPS(sample, "docker")

	a, amb, _ := m.Resolve(model.ProtoTCP, "127.0.0.1", 8080)
	if amb || a == nil || a.ID != "id-a" {
		t.Fatalf("expected container-a for 127.0.0.1:8080, got match=%+v amb=%v", a, amb)
	}
	b, amb, _ := m.Resolve(model.ProtoTCP, "127.0.0.2", 8080)
	if amb || b == nil || b.ID != "id-b" {
		t.Fatalf("expected container-b for 127.0.0.2:8080, got match=%+v amb=%v", b, amb)
	}
	local, amb, _ := m.Resolve(model.ProtoTCP, "192.168.1.5", 8080)
	if amb || local != nil {
		t.Fatalf("unrelated local address must not match any container, got match=%+v amb=%v", local, amb)
	}

	c, amb, cands := m.Resolve(model.ProtoTCP, "0.0.0.0", 9090)
	if !amb || c != nil || len(cands) != 2 {
		t.Fatalf("overlapping wildcards from distinct containers must be ambiguous: match=%+v amb=%v cands=%+v", c, amb, cands)
	}
	c2, amb2, cands2 := m.Resolve(model.ProtoTCP, "127.0.0.1", 9090)
	if !amb2 || c2 != nil || len(cands2) != 2 {
		t.Fatalf("specific socket under overlapping wildcards must be ambiguous: match=%+v amb=%v cands=%+v", c2, amb2, cands2)
	}
}
