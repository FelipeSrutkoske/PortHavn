package ports

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

func TestClassify(t *testing.T) {
	dev := model.PortEntry{
		Port:     5173,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 1234, Name: "node", Cmdline: "node node_modules/.bin/vite", CWD: "/home/dev/meu-saas"},
	}
	Classify(&dev)
	if dev.Category != model.CatDev || dev.Service != "Vite" || dev.ProjectHint != "meu-saas" || dev.Description == "" {
		t.Errorf("expected dev/Vite/meu-saas with description, got %+v", dev)
	}

	infra := model.PortEntry{
		Port:     5432,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 1450, Name: "postgres"},
	}
	Classify(&infra)
	if infra.Category != model.CatInfra || infra.Service != "PostgreSQL" || infra.Description == "" {
		t.Errorf("expected infra/PostgreSQL with description, got %+v", infra)
	}

	sys := model.PortEntry{
		Port:     22,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 500, Name: "sshd"},
	}
	Classify(&sys)
	if sys.Category != model.CatSystem || !sys.Process.IsSystem || sys.Process.DangerWhy == "" {
		t.Errorf("expected system/danger, got %+v", sys)
	}

	dk := model.PortEntry{
		Port:      5432,
		Protocol:  model.ProtoTCP,
		Process:   model.ProcessInfo{PID: 800, Name: "docker-proxy"},
		Container: &model.ContainerInfo{Name: "pg-dev", Image: "postgres:16", Runtime: "docker"},
	}
	Classify(&dk)
	if dk.Category != model.CatDocker || dk.Service != "PostgreSQL" {
		t.Errorf("expected docker/PostgreSQL, got %+v", dk)
	}
}

func TestIsPortFreeAndWait(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to bind ephemeral port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	if IsPortFree(port) {
		_ = ln.Close()
		t.Fatalf("expected bound port %d not to be free", port)
	}

	// Wait until open should succeed immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := WaitForPort(ctx, port, false, 50*time.Millisecond); err != nil {
		_ = ln.Close()
		t.Fatalf("WaitForPort(open) failed: %v", err)
	}

	// Close listener in background and wait until free.
	go func() {
		time.Sleep(120 * time.Millisecond)
		_ = ln.Close()
	}()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel2()
	if err := WaitForPort(ctx2, port, true, 50*time.Millisecond); err != nil {
		t.Fatalf("WaitForPort(free) failed: %v", err)
	}
}

func TestFindFreePorts(t *testing.T) {
	found := FindFreePorts(38000, 38100, 3, map[int]bool{38000: true})
	if len(found) != 3 {
		t.Fatalf("expected 3 free ports, got %v", found)
	}
	for _, p := range found {
		if p == 38000 {
			t.Errorf("skipped occupied port 38000 should not be returned")
		}
	}
}

func TestFindByPortRejectsInvalidProto(t *testing.T) {
	entries := []model.PortEntry{
		{Port: 5353, Protocol: model.ProtoTCP},
		{Port: 5353, Protocol: model.ProtoUDP},
	}
	if got := FindByPort(entries, 5353, model.Protocol("tpc")); len(got) != 0 {
		t.Fatalf("expected empty result for invalid proto, got %+v", got)
	}
	if got := FindByPort(entries, 5353, model.ProtoTCP); len(got) != 1 || got[0].Protocol != model.ProtoTCP {
		t.Fatalf("expected only TCP entry, got %+v", got)
	}
	if got := FindByPort(entries, 5353, model.ProtoUDP); len(got) != 1 || got[0].Protocol != model.ProtoUDP {
		t.Fatalf("expected only UDP entry, got %+v", got)
	}
	if got := FindByPort(entries, 5353, ""); len(got) != 2 {
		t.Fatalf("expected both entries when proto omitted, got %+v", got)
	}
}

func TestSortEntriesStrictWeakOrderingAndUnknownUptime(t *testing.T) {
	modes := []model.SortMode{
		model.SortRelevance,
		model.SortPort,
		model.SortPID,
		model.SortProcess,
		model.SortMemory,
		model.SortUptime,
	}

	base := []model.PortEntry{
		{Port: 4000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Category: model.CatDev, Process: model.ProcessInfo{PID: 200, Name: "node", MemoryKB: 100, StartTime: 0}},
		{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Category: model.CatDev, Process: model.ProcessInfo{PID: 100, Name: "node", MemoryKB: 100, StartTime: 500}},
		{Port: 3000, Protocol: model.ProtoUDP, Address: "127.0.0.1", Category: model.CatDev, Process: model.ProcessInfo{PID: 100, Name: "node", MemoryKB: 100, StartTime: 500}},
		{Port: 5432, Protocol: model.ProtoTCP, Address: "127.0.0.1", Category: model.CatInfra, Process: model.ProcessInfo{PID: 300, Name: "postgres", MemoryKB: 500, StartTime: 100}},
		{Port: 6379, Protocol: model.ProtoTCP, Address: "127.0.0.1", Category: model.CatInfra, Process: model.ProcessInfo{PID: 400, Name: "redis", MemoryKB: 200, StartTime: 0}},
	}

	for _, mode := range modes {
		for _, desc := range []bool{false, true} {
			a := append([]model.PortEntry(nil), base...)
			b := append([]model.PortEntry(nil), base...)
			SortEntries(a, mode, desc)
			SortEntries(b, mode, desc)
			for i := range a {
				if a[i].Key() != b[i].Key() {
					t.Fatalf("non-deterministic sort for mode=%v desc=%v at index %d", mode, desc, i)
				}
			}
			// Reverse input must yield the exact same deterministic order.
			rev := make([]model.PortEntry, len(base))
			for i := range base {
				rev[i] = base[len(base)-1-i]
			}
			SortEntries(rev, mode, desc)
			for i := range a {
				if a[i].Key() != rev[i].Key() {
					t.Fatalf("unstable/invalid ordering for mode=%v desc=%v: %s vs %s", mode, desc, a[i].Key(), rev[i].Key())
				}
			}
			if mode == model.SortUptime {
				// Entries with StartTime==0 must always sit at the tail regardless of desc.
				if a[len(a)-1].Process.StartTime != 0 || a[len(a)-2].Process.StartTime != 0 {
					t.Fatalf("expected unknown uptime last for desc=%v, got %+v", desc, a)
				}
			}
		}
	}
}

func TestFilterDockerIncludesAmbiguous(t *testing.T) {
	entries := []model.PortEntry{
		{Port: 3000, Protocol: model.ProtoTCP, Category: model.CatDev},
		{Port: 8080, Protocol: model.ProtoTCP, Category: model.CatDocker, ContainerAmbiguous: true},
		{Port: 5432, Protocol: model.ProtoTCP, Category: model.CatDocker, Container: &model.ContainerInfo{Name: "pg"}},
	}
	got := FilterEntries(entries, model.CatDocker, "")
	if len(got) != 2 || got[0].Port != 8080 || got[1].Port != 5432 {
		t.Fatalf("expected CatDocker to include ambiguous container, got %+v", got)
	}
}

func TestClassifyFalsePositivesAndCriticalDaemons(t *testing.T) {
	// 1. "airflow" must not trigger "air" (Go/Air).
	airflow := model.PortEntry{
		Port:     8088,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 10, Name: "airflow", Cmdline: "airflow webserver"},
	}
	Classify(&airflow)
	if airflow.Service == "Go / Air" {
		t.Errorf("airflow falsely classified as Go / Air: %+v", airflow)
	}

	// 2. "google-chrome" must not trigger dev hint "go".
	chrome := model.PortEntry{
		Port:     9555,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 11, Name: "google-chrome", Cmdline: "/usr/bin/google-chrome --headless"},
	}
	Classify(&chrome)
	if chrome.Category == model.CatDev {
		t.Errorf("google-chrome falsely classified as dev: %+v", chrome)
	}

	// 3. "decode" must not trigger desktop hint "code" (VS Code).
	decode := model.PortEntry{
		Port:     7777,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 12, Name: "decode", Cmdline: "decode --port 7777"},
	}
	Classify(&decode)
	if decode.Service == "VS Code" {
		t.Errorf("decode falsely classified as VS Code: %+v", decode)
	}

	// 4. Node app with DATABASE_URL=postgres://... in cmdline must not be classified as PostgreSQL.
	nodeEnv := model.PortEntry{
		Port:     3010,
		Protocol: model.ProtoTCP,
		Process:  model.ProcessInfo{PID: 13, Name: "node", Cmdline: "node server.js --db=postgres://localhost/app"},
	}
	Classify(&nodeEnv)
	if nodeEnv.Category == model.CatInfra || nodeEnv.Service == "PostgreSQL" {
		t.Errorf("node app with postgres arg falsely classified as infra: %+v", nodeEnv)
	}

	// 5. Critical OS daemons on ports >= 1024 must still set IsSystem=true and DangerWhy.
	avahi := model.PortEntry{Port: 5353, Protocol: model.ProtoUDP, Process: model.ProcessInfo{PID: 20, Name: "avahi-daemon"}}
	Classify(&avahi)
	if !avahi.Process.IsSystem || avahi.Process.DangerWhy == "" {
		t.Errorf("expected avahi-daemon:5353 to be marked system/dangerous, got %+v", avahi.Process)
	}
	ts := model.PortEntry{Port: 41641, Protocol: model.ProtoUDP, Process: model.ProcessInfo{PID: 21, Name: "tailscaled"}}
	Classify(&ts)
	if !ts.Process.IsSystem || ts.Process.DangerWhy == "" {
		t.Errorf("expected tailscaled:41641 to be marked system/dangerous, got %+v", ts.Process)
	}

	// 6. Ambiguous container must classify as CatDocker with helpful description.
	amb := model.PortEntry{Port: 5432, Protocol: model.ProtoTCP, ContainerAmbiguous: true}
	Classify(&amb)
	if amb.Category != model.CatDocker || amb.Service != "PostgreSQL" {
		t.Errorf("expected ambiguous container on 5432 to be docker/PostgreSQL, got %+v", amb)
	}
}

type noopListener struct{}

func (noopListener) Accept() (net.Conn, error) { return nil, errors.New("closed") }
func (noopListener) Close() error              { return nil }
func (noopListener) Addr() net.Addr            { return &net.TCPAddr{} }

func TestProbeTCPPortIPv6AndPermissionError(t *testing.T) {
	orig := tcpListen
	t.Cleanup(func() { tcpListen = orig })

	// 1. Listener on IPv6 ::1 while IPv4 is free.
	tcpListen = func(network, address string) (net.Listener, error) {
		if network == "tcp6" && (address == "[::]:3000" || address == "[::1]:3000") {
			return nil, syscall.EADDRINUSE
		}
		return noopListener{}, nil
	}
	if res := ProbeTCPPort(3000, ""); res.Status != PortListening {
		t.Fatalf("expected PortListening for IPv6 listener on wildcard probe, got %+v", res)
	}
	if res := ProbeTCPPort(3000, "::1"); res.Status != PortListening {
		t.Fatalf("expected PortListening for ::1 probe, got %+v", res)
	}
	if IsPortFree(3000) {
		t.Fatal("IsPortFree must return false when ::1 is listening")
	}

	// 2. Permission failure must be reported as PortIndeterminate, distinct from listening.
	tcpListen = func(network, address string) (net.Listener, error) {
		return nil, syscall.EACCES
	}
	res := ProbeTCPPort(80, "")
	if res.Status != PortIndeterminate || !errors.Is(res.Err, syscall.EACCES) {
		t.Fatalf("expected PortIndeterminate with EACCES, got %+v", res)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := WaitForPortAddr(ctx, 80, "::1", false, 50*time.Millisecond); err == nil || !errors.Is(err, syscall.EACCES) {
		t.Fatalf("expected WaitForPortAddr(open) to surface EACCES instead of assuming listening, got %v", err)
	}

	// 3. Missing IPv6 support ignored on wildcard probe when IPv4 is free, indeterminate when ::1 requested.
	tcpListen = func(network, address string) (net.Listener, error) {
		if network == "tcp6" {
			return nil, syscall.EAFNOSUPPORT
		}
		return noopListener{}, nil
	}
	if res := ProbeTCPPort(3001, ""); res.Status != PortFree {
		t.Fatalf("expected PortFree on IPv4-only wildcard probe, got %+v", res)
	}
	if res := ProbeTCPPort(3001, "::1"); res.Status != PortIndeterminate {
		t.Fatalf("expected PortIndeterminate when explicit ::1 lacks IPv6 support, got %+v", res)
	}
}
