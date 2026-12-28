package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
	"github.com/FelipeSrutkoske/PortHavn/internal/ports"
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
	if !strings.Contains(view, "porthavn") || !strings.Contains(view, "3000") || !strings.Contains(view, "app-postgres") {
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
	if m.mode != modeHelp || !strings.Contains(m.View(), "Atalhos do PortHavn") {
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

	if !strings.Contains(m.View(), "9002") || !strings.Contains(m.View(), "Container ambíguo") {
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

func TestViewportGeometryInvariant(t *testing.T) {
	tmp := t.TempDir()
	m := New(Options{
		ConfigPath:   filepath.Join(tmp, "config.json"),
		BaselinePath: filepath.Join(tmp, "baseline.json"),
	})
	m.cfg.PinnedPorts = []int{9999}
	m.loading = false
	m.query = ""
	m.applySnapshot(model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Warning:   "1 porta(s) do sistema sem permissão de PID — use sudo porthavn para ver tudo",
		Entries: []model.PortEntry{
			{
				Port:        3000,
				Protocol:    model.ProtoTCP,
				Address:     "127.0.0.1",
				Service:     "Vite",
				Description: "servidor dev Vite com HMR e descrição propositalmente longa para testar quebra de linha",
				ProjectHint: "super-long-monorepo-frontend-workspace",
				Category:    model.CatDev,
				Process: model.ProcessInfo{
					PID:      12345,
					Name:     "node",
					User:     "developer",
					Exe:      "/usr/local/bin/node",
					CWD:      "/home/developer/projects/super-long-monorepo-frontend-workspace/apps/web",
					Cmdline:  "/usr/local/bin/node /home/developer/projects/super-long-monorepo-frontend-workspace/node_modules/.bin/vite --host 0.0.0.0 --port 3000 --strictPort",
					MemoryKB: 256000,
					Uptime:   "3h12m",
					Children: []int{12346, 12347, 12348},
				},
			},
			{
				Port:        5432,
				Protocol:    model.ProtoTCP,
				Address:     "0.0.0.0",
				Service:     "PostgreSQL",
				Description: "container postgres:16-alpine · banco relacional PostgreSQL",
				Category:    model.CatDocker,
				Process:     model.ProcessInfo{PID: 2002, Name: "docker-proxy", MemoryKB: 12288, Uptime: "2d"},
				ExtraPIDs:   []int{2003, 2004},
				Container: &model.ContainerInfo{
					ID:      "abcdef123456",
					Name:    "production-replica-postgres-primary",
					Image:   "postgres:16-alpine",
					Status:  "Up 2 days (healthy)",
					Project: "core-platform",
					Runtime: "docker",
				},
			},
			{
				Port:     22,
				Protocol: model.ProtoTCP,
				Address:  "0.0.0.0",
				Service:  "SSH",
				Category: model.CatSystem,
				Process:  model.ProcessInfo{PID: 0, Unknown: true, IsSystem: true, DangerWhy: "acesso remoto SSH"},
			},
		},
	})

	sizes := [][2]int{
		{60, 18},
		{80, 24},
		{100, 28},
		{110, 32},
		{130, 36},
		{180, 48},
	}

	assertBounds := func(label string, modelState Model) {
		t.Helper()
		view := modelState.View()
		lines := strings.Split(view, "\n")
		if len(lines) != modelState.height {
			t.Errorf("%s %dx%d: got %d lines, want %d\n%s", label, modelState.width, modelState.height, len(lines), modelState.height, view)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > modelState.width {
				t.Errorf("%s %dx%d: line %d width %d > %d: %q", label, modelState.width, modelState.height, i+1, w, modelState.width, line)
			}
		}
	}

	for _, sz := range sizes {
		m.width = sz[0]
		m.height = sz[1]
		m.mode = modeNormal
		m.query = ""
		m.clampScroll()
		assertBounds("normal", m)

		m.mode = modeSearch
		m.query = "3000"
		m.recomputeVisible()
		assertBounds("search", m)

		m.query = ""
		m.recomputeVisible()
		m.mode = modeHelp
		assertBounds("help", m)

		m.mode = modeInspectModal
		assertBounds("inspect", m)

		m.mode = modeFreePorts
		m.freeLoading = false
		m.freeList = []int{3001, 3002}
		assertBounds("free", m)

		m.mode = modeDiff
		assertBounds("diff", m)

		m.openKillModal(m.visible[0], false)
		assertBounds("kill", m)
	}
}

func TestKillModalBlockedPID0AndPID1(t *testing.T) {
	for _, pid := range []int{0, 1} {
		called := false
		sc := fakeScanner{fn: func(ctx context.Context) (model.Snapshot, error) {
			called = true
			return model.Snapshot{}, nil
		}}
		m := New(Options{Scanner: sc})
		m.width = 120
		m.height = 32
		m.loading = false
		m.applySnapshot(model.Snapshot{
			Source:    "ss",
			Timestamp: time.Now(),
			Entries: []model.PortEntry{
				{Port: 22, Protocol: model.ProtoTCP, Address: "0.0.0.0", Service: "SSH", Category: model.CatSystem, Process: model.ProcessInfo{PID: pid, Name: "init", Unknown: pid == 0}},
			},
		})

		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
		m = next.(Model)
		view := m.View()
		if strings.Contains(view, "enter/y") || strings.Contains(view, "confirmar") {
			t.Fatalf("blocked modal for PID %d must hide confirm hint:\n%s", pid, view)
		}
		if strings.Contains(view, "f força") || strings.Contains(view, "t árvore") || strings.Contains(view, "d docker") {
			t.Fatalf("blocked modal for PID %d must hide toggle hints:\n%s", pid, view)
		}

		// f / t / d must be no-ops while blocked.
		for _, k := range []rune{'f', 't', 'd'} {
			next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k}})
			m = next.(Model)
			if m.killForce || m.killTree || m.killDocker {
				t.Fatalf("toggle %q must be disabled while blocked (PID %d)", string(k), pid)
			}
		}

		// Confirming must close modal with warning toast and NEVER call scanner/KillEntry.
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		m = next.(Model)
		if m.mode != modeNormal || called || m.toastLevel != toastWarning || m.toast == "" {
			t.Fatalf("blocked confirm for PID %d failed: mode=%v called=%v level=%v toast=%q", pid, m.mode, called, m.toastLevel, m.toast)
		}
	}
}

func TestTabSelectionPreservationAndHideSystemAcrossTabs(t *testing.T) {
	m := New(Options{})
	m.width = 120
	m.height = 32
	m.loading = false
	m.applySnapshot(model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Entries: []model.PortEntry{
			{Port: 3000, Protocol: model.ProtoTCP, Address: "127.0.0.1", Category: model.CatDev, Process: model.ProcessInfo{PID: 100, Name: "node"}},
			{Port: 5432, Protocol: model.ProtoTCP, Address: "0.0.0.0", Category: model.CatDocker, Process: model.ProcessInfo{PID: 200, Name: "docker-proxy"}, Container: &model.ContainerInfo{ID: "c1", Name: "pg", Runtime: "docker"}},
			{Port: 53, Protocol: model.ProtoUDP, Address: "127.0.0.53", Category: model.CatSystem, Process: model.ProcessInfo{PID: 0, Unknown: true}},
			{Port: 22, Protocol: model.ProtoTCP, Address: "0.0.0.0", Category: model.CatSystem, Process: model.ProcessInfo{PID: 0, Unknown: true}},
		},
	})

	// Move cursor to port 5432 (index 1 in Todos).
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if sel, ok := m.selectedEntry(); !ok || sel.Port != 5432 {
		t.Fatalf("expected 5432 selected, got %+v", sel)
	}

	// Switch to TCP tab (6) — 5432 is present and must remain selected.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'6'}})
	m = next.(Model)
	if sel, ok := m.selectedEntry(); !ok || sel.Port != 5432 {
		t.Fatalf("expected 5432 preserved on TCP tab, got %+v", sel)
	}

	// Press u on TCP tab — unknown port 22 must be hidden.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	m = next.(Model)
	if len(m.visible) != 2 || m.countForTab(model.CatTCP) != 2 {
		t.Fatalf("expected hideSystem to hide unknown TCP port 22, visible=%d count=%d", len(m.visible), m.countForTab(model.CatTCP))
	}

	// Switch to UDP tab (7) — unknown port 53 must be hidden too.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'7'}})
	m = next.(Model)
	if len(m.visible) != 0 || m.countForTab(model.CatUDP) != 0 {
		t.Fatalf("expected hideSystem to hide unknown UDP port 53, visible=%d count=%d", len(m.visible), m.countForTab(model.CatUDP))
	}

	// Switch to Sistema tab (8) — pressing u must show info toast without toggling hideSystem.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'8'}})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	m = next.(Model)
	if !m.hideSystem || !strings.Contains(m.toast, "Sistema") {
		t.Fatalf("expected hideSystem unchanged and info toast on Sistema tab, hide=%v toast=%q", m.hideSystem, m.toast)
	}
}

func TestSearchCtrlUCtrlWAndArrowNavigation(t *testing.T) {
	m := New(Options{})
	m.width = 120
	m.height = 30
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = next.(Model)
	for _, r := range "tcp 3000" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}

	// ctrl+w removes "3000" leaving "tcp ", matching both entries.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlW})
	m = next.(Model)
	if m.query != "tcp " || len(m.visible) != 2 {
		t.Fatalf("expected ctrl+w to leave 'tcp ' with 2 matches, got query=%q len=%d", m.query, len(m.visible))
	}
	if !strings.Contains(m.View(), "2/2") {
		t.Fatalf("expected live match counter in search bar:\n%s", m.View())
	}

	// Down arrow moves cursor inside search mode without leaving search mode.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if m.mode != modeSearch || m.cursor != 1 {
		t.Fatalf("expected arrow navigation inside search mode, mode=%v cursor=%d", m.mode, m.cursor)
	}

	// ctrl+u clears query completely.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	m = next.(Model)
	if m.query != "" || m.mode != modeSearch {
		t.Fatalf("expected ctrl+u to clear query in search mode, query=%q mode=%v", m.query, m.mode)
	}
}

func TestFreePortsModalAndPinning(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	m := New(Options{ConfigPath: cfgPath})
	m.width = 120
	m.height = 30
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	m.mode = modeFreePorts
	m.freeLoading = false
	m.freeList = nil
	if !strings.Contains(m.View(), "Nenhuma porta livre encontrada") {
		t.Fatalf("expected empty non-loading message:\n%s", m.View())
	}

	next, _ := m.Update(freePortsMsg{start: 3000, ports: []int{3001, 3002, 3003}})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if m.freeCursor != 1 {
		t.Fatalf("expected freeCursor=1, got %d", m.freeCursor)
	}
	// Pin selected free port 3002 to isolated config.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = next.(Model)
	if !m.cfg.PinnedSet()[3002] || !strings.Contains(m.View(), "★") {
		t.Fatalf("expected port 3002 pinned in modal:\n%s", m.View())
	}
}

func TestDiffModalSaveLiveCompareAndDelete(t *testing.T) {
	tmp := t.TempDir()
	m := New(Options{
		ConfigPath:   filepath.Join(tmp, "config.json"),
		BaselinePath: filepath.Join(tmp, "baseline.json"),
	})
	m.width = 120
	m.height = 32
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	// Open diff modal before saving.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	m = next.(Model)
	if m.mode != modeDiff || !strings.Contains(m.View(), "Nenhuma referência salva") {
		t.Fatalf("expected empty diff prompt:\n%s", m.View())
	}

	// Save current baseline with s.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = next.(Model)
	if m.diffBaseline == nil || !strings.Contains(m.View(), "Nenhuma alteração detectada") {
		t.Fatalf("expected clean baseline after save:\n%s", m.View())
	}

	// New snapshot escalates 3000 from local -> rede and adds 5173.
	escalated := sampleSnapshot()
	escalated.Entries[0].Address = "0.0.0.0"
	escalated.Entries = append(escalated.Entries, model.PortEntry{
		Port:     5173,
		Protocol: model.ProtoTCP,
		Address:  "127.0.0.1",
		Service:  "Vite",
		Category: model.CatDev,
		Process:  model.ProcessInfo{PID: 3003, Name: "vite"},
	})
	m.applySnapshot(escalated)
	diffView := m.View()
	if !strings.Contains(diffView, "local -> rede") || !strings.Contains(diffView, "5173") {
		t.Fatalf("expected live escalation and added port in diff modal:\n%s", diffView)
	}

	// Delete baseline with d.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	m = next.(Model)
	if m.diffBaseline != nil || !strings.Contains(m.View(), "Nenhuma referência salva") {
		t.Fatalf("expected baseline deleted:\n%s", m.View())
	}
}

func TestInspectModalScrollAndClosedEntryFallback(t *testing.T) {
	m := New(Options{})
	m.width = 80
	m.height = 18
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	m = next.(Model)
	if m.mode != modeInspectModal || m.inspectScroll != 0 {
		t.Fatalf("expected modeInspectModal with scroll 0, mode=%v scroll=%d", m.mode, m.inspectScroll)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if m.inspectScroll != 1 {
		t.Fatalf("expected inspectScroll=1, got %d", m.inspectScroll)
	}

	// If entries disappear during refresh, modal renders fallback safely.
	m.applySnapshot(model.Snapshot{Source: "ss", Timestamp: time.Now()})
	if !strings.Contains(m.View(), "Porta encerrada.") {
		t.Fatalf("expected safe closed-entry fallback:\n%s", m.View())
	}
}
