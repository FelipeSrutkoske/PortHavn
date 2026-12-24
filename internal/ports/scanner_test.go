package ports

import (
	"context"
	"net"
	"testing"
	"time"

	"havn/internal/model"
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
