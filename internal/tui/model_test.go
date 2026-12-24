package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"havn/internal/model"
	"havn/internal/ports"
)

type fakeScanner struct {
	fn func(ctx context.Context) (model.Snapshot, error)
}

func (f fakeScanner) Scan(ctx context.Context) (model.Snapshot, error) {
	return f.fn(ctx)
}

func sampleSnapshot() model.Snapshot {
	return model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Entries: []model.PortEntry{
			{
				Port:     3000,
				Protocol: model.ProtoTCP,
				Address:  "127.0.0.1",
				Service:  "Dev Web",
				Category: model.CatDev,
				Process:  model.ProcessInfo{PID: 1001, Name: "node", Cmdline: "node server.js", CWD: "/home/dev/web", MemoryKB: 81920, Uptime: "12m"},
			},
			{
				Port:     5432,
				Protocol: model.ProtoTCP,
				Address:  "0.0.0.0",
				Service:  "PostgreSQL",
				Category: model.CatDocker,
				Process:  model.ProcessInfo{PID: 2002, Name: "docker-proxy", MemoryKB: 12288, Uptime: "2h"},
				Container: &model.ContainerInfo{
					ID:      "abc123",
					Name:    "app-postgres",
					Image:   "postgres:16",
					Status:  "Up 2 hours",
					Runtime: "docker",
				},
			},
		},
	}
}

func TestModelNavigationAndViews(t *testing.T) {
	m := New(Options{})
	m.width = 130
	m.height = 36
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	if len(m.visible) != 2 {
		t.Fatalf("expected 2 visible entries, got %d", len(m.visible))
	}

	// Wide view should contain both table and inspector.
	view := m.View()
	if !strings.Contains(view, "havn") || !strings.Contains(view, "3000") || !strings.Contains(view, "app-postgres") {
		t.Fatalf("unexpected wide view output:\n%s", view)
	}

	// Switch to Docker tab.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	m = next.(Model)
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected only docker port 5432, got %+v", m.visible)
	}

	// Back to All tab — selection should stay pinned to 5432.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	m = next.(Model)

	// Open kill modal with x (should target Docker container 5432), toggle force, then cancel with esc.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = next.(Model)
	if m.mode != modeConfirmKill {
		t.Fatalf("expected modeConfirmKill, got %v", m.mode)
	}
	modalView := m.View()
	if !strings.Contains(modalView, "Prévia: liberar porta 5432/TCP?") || !strings.Contains(modalView, "docker stop app-postgres (abc123)") {
		t.Fatalf("expected docker kill modal header, got:\n%s", modalView)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = next.(Model)
	if !m.killForce {
		t.Fatalf("expected killForce toggled on")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.mode != modeNormal {
		t.Fatalf("expected modeNormal after esc, got %v", m.mode)
	}

	// Narrow view should still render cleanly and open inspect modal on enter.
	m.width = 80
	m.height = 24
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.mode != modeInspectModal {
		t.Fatalf("expected modeInspectModal on narrow terminal, got %v", m.mode)
	}
	if !strings.Contains(m.View(), "Porta 5432/TCP") {
		t.Fatalf("expected inspect modal content")
	}

	// Close modal and open help.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(Model)
	if m.mode != modeHelp || !strings.Contains(m.View(), "Atalhos do Havn") {
		t.Fatalf("expected help modal content")
	}
}

func TestModelSearchFilter(t *testing.T) {
	m := New(Options{})
	m.width = 120
	m.height = 30
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = next.(Model)
	for _, r := range "postgres" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected search 'postgres' to match 5432, got %+v", m.visible)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if len(m.visible) != 2 || m.query != "" {
		t.Fatalf("expected esc to clear search, got query=%q len=%d", m.query, len(m.visible))
	}
}

func TestStaleScanDoesNotRestoreKilledProcess(t *testing.T) {
	m := New(Options{})
	m.width = 120
	m.height = 30

	oldSnap := sampleSnapshot()
	newSnap := model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Entries:   []model.PortEntry{oldSnap.Entries[1]}, // port 3000 killed
	}

	// Simulate scan #1 (old) started, then scan #2 (new) started.
	m.scanSeq = 1
	_ = m.startScan() // seq = 2
	if m.scanSeq != 2 {
		t.Fatalf("expected scanSeq=2, got %d", m.scanSeq)
	}

	// New scan (#2) completes first without port 3000.
	next, _ := m.Update(scanMsg{seq: 2, snapshot: newSnap})
	m = next.(Model)
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected only port 5432 after newer scan, got %+v", m.visible)
	}

	// Old scan (#1) arrives late containing port 3000 — must be ignored.
	next, _ = m.Update(scanMsg{seq: 1, snapshot: oldSnap})
	m = next.(Model)
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("stale scan restored killed process: %+v", m.visible)
	}

	// Late error on stale scan must not overwrite lastErr.
	next, _ = m.Update(scanMsg{seq: 1, err: errors.New("stale error")})
	m = next.(Model)
	if m.lastErr != "" {
		t.Fatalf("stale scan error leaked into model: %q", m.lastErr)
	}
}

func TestConfirmKillRevalidatesChangedOwner(t *testing.T) {
	currentOwner := model.PortEntry{
		Port:     3000,
		Protocol: model.ProtoTCP,
		Address:  "127.0.0.1",
		Process:  model.ProcessInfo{PID: 9999, Name: "new-node", StartID: "222"},
	}
	sc := fakeScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
		return model.Snapshot{Entries: []model.PortEntry{currentOwner}}, nil
	}}

	m := New(Options{Scanner: sc})
	m.width = 120
	m.height = 30
	m.loading = false
	m.applySnapshot(model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Entries: []model.PortEntry{
			{
				Port:     3000,
				Protocol: model.ProtoTCP,
				Address:  "127.0.0.1",
				Process:  model.ProcessInfo{PID: 1001, Name: "old-node", StartID: "111"},
			},
		},
	})

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = next.(Model)
	if m.mode != modeConfirmKill {
		t.Fatalf("expected modeConfirmKill, got %v", m.mode)
	}

	// Confirm kill while scanner now reports PID 9999 on port 3000.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected kill command batch")
	}

	var done killDoneMsg
	found := false
	batch := cmd()
	if bm, ok := batch.(tea.BatchMsg); ok && len(bm) >= 2 {
		if msg, ok := bm[1]().(killDoneMsg); ok {
			done = msg
			found = true
		}
	}
	if !found {
		t.Fatal("did not find killDoneMsg in batch")
	}
	if !done.result.Changed || done.result.Released {
		t.Fatalf("expected changed/aborted kill result, got %+v", done.result)
	}
}

func TestKillModalBlocksAmbiguousContainerAndCyclesExtraPIDs(t *testing.T) {
	m := New(Options{})
	m.width = 130
	m.height = 36
	m.loading = false
	m.applySnapshot(model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Entries: []model.PortEntry{
			{
				Port:               8080,
				Protocol:           model.ProtoTCP,
				Address:            "0.0.0.0",
				Process:            model.ProcessInfo{PID: 9001, Name: "node"},
				ExtraPIDs:          []int{9002},
				ContainerAmbiguous: true,
				ContainerCandidates: []*model.ContainerInfo{
					{ID: "id-a", Name: "web-a", Runtime: "docker"},
					{ID: "id-b", Name: "web-b", Runtime: "docker"},
				},
			},
		},
	})

	if !strings.Contains(m.View(), "9002") || !strings.Contains(m.View(), "CONTAINER AMBÍGUO") {
		t.Fatalf("expected inspector to show extra PID and ambiguity warning:\n%s", m.View())
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = next.(Model)
	if m.killDocker {
		t.Fatal("killDocker must stay false when container association is ambiguous")
	}
	if !strings.Contains(m.View(), "ambígua") || !strings.Contains(m.View(), "1/2") {
		t.Fatalf("expected modal ambiguity warning and owner switcher:\n%s", m.View())
	}

	// Tab switches to extra owner PID 9002.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.killTarget.Process.PID != 9002 {
		t.Fatalf("expected tab to switch owner to 9002, got %d", m.killTarget.Process.PID)
	}

	// Confirming must refuse ambiguous container association without launching KillEntry.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if !strings.Contains(m.toast, "ambígua") {
		t.Fatalf("expected ambiguity toast, got %q", m.toast)
	}
}

func TestKillModalPreviewMatchesPlanAndShowsTreeWarning(t *testing.T) {
	m := New(Options{})
	m.width = 130
	m.height = 36
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	// Select port 3000 (first entry), open preview modal, enable tree with fake descendants + warning.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	m = next.(Model)
	m.killTree = true
	m.killTreeInfo = ports.TreeResult{
		PIDs:      []int{1001, 1011, 1012},
		Supported: true,
		Warning:   "profundidade limitada",
	}

	plan := m.currentKillPlan()
	if plan.Action != "SIGTERM" || !plan.Tree || len(plan.Descendants) != 2 {
		t.Fatalf("unexpected kill modal plan: %+v", plan)
	}
	modal := m.View()
	if !strings.Contains(modal, "1011, 1012") || !strings.Contains(modal, "profundidade limitada") {
		t.Fatalf("expected modal preview to show descendants and warning:\n%s", modal)
	}
}
