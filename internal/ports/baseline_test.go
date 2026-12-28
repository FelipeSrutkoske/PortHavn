package ports

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

func TestBuildAndDiffBaseline(t *testing.T) {
	now := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	initial := []model.PortEntry{
		{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "Dev Web", Process: model.ProcessInfo{PID: 100, Name: "node"}},
		{Port: 5432, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "PostgreSQL", Process: model.ProcessInfo{PID: 200, Name: "postgres"}},
		{Port: 6379, Protocol: model.ProtoTCP, Address: "0.0.0.0", Service: "Redis", Process: model.ProcessInfo{PID: 300, Name: "redis-server"}},
		{Port: 8080, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "API", Process: model.ProcessInfo{PID: 400, Name: "api"}},
		{Port: 8080, Protocol: model.ProtoTCP, Address: "::1", Service: "API", Process: model.ProcessInfo{PID: 400, Name: "api"}},
		{Port: 9000, Protocol: model.ProtoTCP, Address: "192.168.1.10", Service: "MinIO", Process: model.ProcessInfo{PID: 500, Name: "minio"}},
	}

	base := BuildBaseline("meu-app", "/work/meu-app", initial, now)
	if len(base.Entries) != 5 {
		t.Fatalf("expected 5 grouped baseline entries, got %d: %+v", len(base.Entries), base.Entries)
	}

	current := []model.PortEntry{
		{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "Dev Web", Process: model.ProcessInfo{PID: 999, Name: "node"}},
		{Port: 6379, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "Redis", Process: model.ProcessInfo{PID: 301, Name: "redis-server"}},
		{Port: 8080, Protocol: model.ProtoTCP, Address: "0.0.0.0", Service: "API", Process: model.ProcessInfo{PID: 401, Name: "api"}},
		{Port: 9000, Protocol: model.ProtoTCP, Address: "0.0.0.0", Service: "MinIO", Process: model.ProcessInfo{PID: 501, Name: "minio"}},
		{Port: 5173, Protocol: model.ProtoTCP, Address: "::1", Service: "Vite", Process: model.ProcessInfo{PID: 600, Name: "vite"}},
	}

	diff := DiffBaseline(base, current, now.Add(time.Minute))
	if !diff.HasChanges || !diff.HasEscalation {
		t.Fatalf("expected HasChanges=true and HasEscalation=true, got %+v", diff)
	}
	if diff.Unchanged != 1 {
		t.Fatalf("expected 1 unchanged entry (3000), got %d", diff.Unchanged)
	}
	if len(diff.Added) != 1 || diff.Added[0].Port != 5173 {
		t.Fatalf("expected Added=[5173], got %+v", diff.Added)
	}
	if len(diff.Removed) != 1 || diff.Removed[0].Port != 5432 {
		t.Fatalf("expected Removed=[5432], got %+v", diff.Removed)
	}
	if len(diff.ExposureChanges) != 3 {
		t.Fatalf("expected 3 exposure changes, got %+v", diff.ExposureChanges)
	}

	// 6379: rede -> local (narrowed, not escalated)
	ch6379 := diff.ExposureChanges[0]
	if ch6379.Port != 6379 || ch6379.Escalated || ch6379.LocalToAll || ch6379.BeforeExposure != "rede" || ch6379.AfterExposure != "local" {
		t.Fatalf("unexpected 6379 exposure change: %+v", ch6379)
	}
	// 8080: local (127.0.0.1, ::1) -> rede (0.0.0.0) (escalated + local_to_all)
	ch8080 := diff.ExposureChanges[1]
	if ch8080.Port != 8080 || !ch8080.Escalated || !ch8080.LocalToAll ||
		!reflect.DeepEqual(ch8080.BeforeAddresses, []string{"127.0.0.1", "::1"}) ||
		!reflect.DeepEqual(ch8080.AfterAddresses, []string{"0.0.0.0"}) {
		t.Fatalf("unexpected 8080 exposure change: %+v", ch8080)
	}
	// 9000: privado -> rede (escalated, NOT local_to_all)
	ch9000 := diff.ExposureChanges[2]
	if ch9000.Port != 9000 || !ch9000.Escalated || ch9000.LocalToAll || ch9000.BeforeExposure != "privado" || ch9000.AfterExposure != "rede" {
		t.Fatalf("unexpected 9000 exposure change: %+v", ch9000)
	}

	// Identical scan produces zero changes.
	noDiff := DiffBaseline(base, initial, now.Add(2*time.Minute))
	if noDiff.HasChanges || noDiff.HasEscalation || noDiff.Unchanged != 5 {
		t.Fatalf("expected no changes for identical snapshot, got %+v", noDiff)
	}
}

func TestBaselinePersistenceAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "baselines", "proj.json")

	if _, err := LoadBaselineFrom(path); err == nil || !strings.Contains(err.Error(), "diff save") {
		t.Fatalf("expected helpful missing baseline error, got %v", err)
	}

	orig := BuildBaseline("proj", "/tmp/proj", []model.PortEntry{
		{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Service: "Web"},
	}, time.Now())
	if err := SaveBaselineTo(path, orig); err != nil {
		t.Fatalf("SaveBaselineTo failed: %v", err)
	}

	loaded, err := LoadBaselineFrom(path)
	if err != nil {
		t.Fatalf("LoadBaselineFrom failed: %v", err)
	}
	if loaded.Project != "proj" || len(loaded.Entries) != 1 || loaded.Entries[0].Port != 3000 {
		t.Fatalf("unexpected loaded baseline: %+v", loaded)
	}

	// Corrupted baseline must return error instead of pretending baseline is empty.
	if err := os.WriteFile(path, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBaselineFrom(path); err == nil {
		t.Fatal("expected error for corrupted baseline JSON")
	}

	if err := DeleteBaseline(path); err != nil {
		t.Fatalf("DeleteBaseline failed: %v", err)
	}
	if err := DeleteBaseline(path); err == nil {
		t.Fatal("expected error deleting non-existent baseline")
	}
}

func TestBaselinePathDeterministicAndIsolated(t *testing.T) {
	p1 := BaselinePath("/work/team-a/app")
	p2 := BaselinePath("/work/team-b/app")
	if p1 == p2 {
		t.Fatalf("distinct project paths with same basename must not collide: %s", p1)
	}
	if p1 != BaselinePath("/work/team-a/app") {
		t.Fatal("BaselinePath must be deterministic")
	}
}
