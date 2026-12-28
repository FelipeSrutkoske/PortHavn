package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/FelipeSrutkoske/PortHavn/internal/config"
	"github.com/FelipeSrutkoske/PortHavn/internal/model"
	"github.com/FelipeSrutkoske/PortHavn/internal/ports"
)

type fakeScanner struct {
	fn func(ctx context.Context) (model.Snapshot, error)
}

func (f fakeScanner) Scan(ctx context.Context) (model.Snapshot, error) {
	return f.fn(ctx)
}

func keyRune(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

func keySpecial(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func viewString(m Model) string {
	return ansiRe.ReplaceAllString(m.View().Content, "")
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
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 130
	m.height = 36
	m.loading = false
	m.scanning = false
	m.applySnapshot(sampleSnapshot())

	if len(m.visible) != 2 {
		t.Fatalf("expected 2 visible entries, got %d", len(m.visible))
	}

	v := m.View()
	if !v.AltScreen || v.MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected AltScreen + MouseModeCellMotion, got alt=%v mouse=%v", v.AltScreen, v.MouseMode)
	}
	view := v.Content
	if !strings.Contains(view, "PortHavn :: Portas") || !strings.Contains(view, "3000") || !strings.Contains(view, "app-postgres") || !strings.Contains(view, "CMD") || !strings.Contains(view, "ss -H -tulpn") {
		t.Fatalf("unexpected wide view output:\n%s", view)
	}

	// Switch to Docker tab ([3] Docker).
	next, _ := m.Update(keyRune('3'))
	m = next.(Model)
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected only docker port 5432, got %+v", m.visible)
	}

	// Back to All tab ([1] Todas) — selection stays pinned to 5432.
	next, _ = m.Update(keyRune('1'))
	m = next.(Model)

	// Open kill modal with x (should target Docker container 5432), toggle force, then cancel with esc.
	next, _ = m.Update(keyRune('x'))
	m = next.(Model)
	if m.mode != modeConfirmKill {
		t.Fatalf("expected modeConfirmKill, got %v", m.mode)
	}
	modalView := viewString(m)
	if !strings.Contains(modalView, "Prévia: liberar porta 5432/TCP?") || !strings.Contains(modalView, "docker stop app-postgres (abc123)") {
		t.Fatalf("expected docker kill modal header, got:\n%s", modalView)
	}
	next, _ = m.Update(keyRune('f'))
	m = next.(Model)
	if !m.killForce {
		t.Fatalf("expected killForce toggled on")
	}
	next, _ = m.Update(keySpecial(tea.KeyEsc))
	m = next.(Model)
	if m.mode != modeNormal {
		t.Fatalf("expected modeNormal after esc, got %v", m.mode)
	}

	// k also opens safe kill confirmation modal (matches footer x/k:liberar).
	next, _ = m.Update(keyRune('k'))
	m = next.(Model)
	if m.mode != modeConfirmKill {
		t.Fatalf("expected 'k' to open kill confirmation modal, got %v", m.mode)
	}
	next, _ = m.Update(keySpecial(tea.KeyEsc))
	m = next.(Model)

	// Narrow view stacks vertically and opens inspect modal on enter.
	m.width = 80
	m.height = 24
	m.resizeViewports()
	next, _ = m.Update(keySpecial(tea.KeyEnter))
	m = next.(Model)
	if m.mode != modeInspectModal {
		t.Fatalf("expected modeInspectModal on narrow terminal, got %v", m.mode)
	}
	if !strings.Contains(viewString(m), "Porta 5432/TCP") {
		t.Fatalf("expected inspect modal content:\n%s", viewString(m))
	}

	// Close modal and open help with h and ?.
	next, _ = m.Update(keySpecial(tea.KeyEsc))
	m = next.(Model)
	next, _ = m.Update(keyRune('h'))
	m = next.(Model)
	if m.mode != modeHelp || !strings.Contains(viewString(m), "Guia de Atalhos do PortHavn") {
		t.Fatalf("expected help modal content with 'h':\n%s", viewString(m))
	}
	next, _ = m.Update(keyRune('h'))
	m = next.(Model)
	if m.mode != modeNormal {
		t.Fatalf("expected second 'h' to close help modal")
	}
	next, _ = m.Update(keyRune('?'))
	m = next.(Model)
	if m.mode != modeHelp {
		t.Fatalf("expected '?' to open help modal")
	}
}

func TestModelSearchFilter(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 120
	m.height = 30
	m.loading = false
	m.scanning = false
	m.applySnapshot(sampleSnapshot())

	next, _ := m.Update(keyRune('/'))
	m = next.(Model)
	for _, r := range "postgres" {
		next, _ = m.Update(keyRune(r))
		m = next.(Model)
	}
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected search 'postgres' to match 5432, got %+v", m.visible)
	}
	if !strings.Contains(viewString(m), "1/2") {
		t.Fatalf("expected match count 1/2 in search bar:\n%s", viewString(m))
	}

	next, _ = m.Update(keySpecial(tea.KeyEsc))
	m = next.(Model)
	if len(m.visible) != 2 || m.query != "" {
		t.Fatalf("expected esc to clear search, got query=%q len=%d", m.query, len(m.visible))
	}
}

func TestThemeModalLivePreviewSaveAndCancel(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := config.SaveTo(cfgPath, config.Config{PinnedPorts: []int{3000}, Theme: "charm"}); err != nil {
		t.Fatalf("seed config failed: %v", err)
	}
	m := New(Options{ConfigPath: cfgPath})
	m.width = 120
	m.height = 32
	m.loading = false
	m.scanning = false
	m.applySnapshot(sampleSnapshot())

	if got := len(availableThemes()); got != 13 {
		t.Fatalf("expected 13 themes matching Ygg, got %d", got)
	}

	// Open theme picker with T, move down to catppuccin, verify live preview, cancel restores charm.
	next, _ := m.Update(keyRune('T'))
	m = next.(Model)
	if m.mode != modeTheme || !strings.Contains(viewString(m), "Escolher Tema") || !strings.Contains(viewString(m), "●●●") {
		t.Fatalf("expected theme modal with swatches:\n%s", viewString(m))
	}
	next, _ = m.Update(keyRune('j'))
	m = next.(Model)
	if m.styles.theme.ID != "catppuccin" {
		t.Fatalf("expected live preview 'catppuccin', got %q", m.styles.theme.ID)
	}
	next, _ = m.Update(keySpecial(tea.KeyEsc))
	m = next.(Model)
	if m.mode != modeNormal || m.styles.theme.ID != "charm" {
		t.Fatalf("expected Esc to restore 'charm', mode=%v theme=%q", m.mode, m.styles.theme.ID)
	}

	// Open again, move to dracula (index 2), save with Enter — preserves pinned_ports!
	next, _ = m.Update(keyRune('T'))
	m = next.(Model)
	next, _ = m.Update(keyRune('j'))
	m = next.(Model)
	next, _ = m.Update(keyRune('j'))
	m = next.(Model)
	next, _ = m.Update(keySpecial(tea.KeyEnter))
	m = next.(Model)
	if m.mode != modeNormal || m.styles.theme.ID != "dracula" {
		t.Fatalf("expected 'dracula' saved, mode=%v theme=%q", m.mode, m.styles.theme.ID)
	}
	reloaded := config.LoadFrom(cfgPath)
	if reloaded.Theme != "dracula" || len(reloaded.PinnedPorts) != 1 || reloaded.PinnedPorts[0] != 3000 {
		t.Fatalf("expected persisted theme + preserved pinned ports, got %+v", reloaded)
	}
}

func TestMouseClickTabsRowsAndWheelScroll(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 120
	m.height = 30
	m.loading = false
	m.scanning = false
	m.applySnapshot(sampleSnapshot())

	leftW, _, _, _ := m.paneDimensions()
	innerW := max(16, leftW-4)
	_, hits := m.computeTabsRow(innerW)
	if len(hits) < 3 {
		t.Fatalf("expected at least 3 tab hit regions, got %d", len(hits))
	}
	// Click Docker tab (index 2).
	dockerHit := hits[2]
	next, _ := m.Update(tea.MouseClickMsg{
		X:      2 + dockerHit.startX,
		Y:      4, // header (3) + top border (1)
		Button: tea.MouseLeft,
	})
	m = next.(Model)
	if m.activeTab != 2 || len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected click on Docker tab to switch to Docker, tab=%d visible=%+v", m.activeTab, m.visible)
	}

	// Click back to All tab (index 0).
	allHit := hits[0]
	next, _ = m.Update(tea.MouseClickMsg{
		X:      2 + allHit.startX,
		Y:      4,
		Button: tea.MouseLeft,
	})
	m = next.(Model)
	if m.activeTab != 0 || len(m.visible) != 2 {
		t.Fatalf("expected click on All tab, tab=%d len=%d", m.activeTab, len(m.visible))
	}

	// Click second row in table (header 3 + border 1 + tabs/div/tblHdr 3 = row 0 at Y=7, row 1 at Y=8).
	next, _ = m.Update(tea.MouseClickMsg{
		X:      5,
		Y:      8,
		Button: tea.MouseLeft,
	})
	m = next.(Model)
	if m.cursor != 1 {
		t.Fatalf("expected click on row 1 to set cursor=1, got %d", m.cursor)
	}

	// Wheel up over left pane moves cursor back to 0.
	m.lastListWheelAt = time.Time{}
	next, _ = m.Update(tea.MouseWheelMsg{X: 5, Y: 8, Button: tea.MouseWheelUp})
	m = next.(Model)
	if m.cursor != 0 {
		t.Fatalf("expected wheel up over left pane to move cursor=0, got %d", m.cursor)
	}

	// Wheel down over right pane scrolls inspector viewport without changing cursor.
	next, _ = m.Update(tea.MouseWheelMsg{X: leftW + 4, Y: 10, Button: tea.MouseWheelDown})
	m = next.(Model)
	if m.cursor != 0 {
		t.Fatalf("expected wheel over right pane to keep cursor=0, got %d", m.cursor)
	}
}

func TestStaleScanDoesNotRestoreKilledProcess(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 120
	m.height = 30

	oldSnap := sampleSnapshot()
	newSnap := model.Snapshot{
		Source:    "ss",
		Timestamp: time.Now(),
		Entries:   []model.PortEntry{oldSnap.Entries[1]},
	}

	m.scanSeq = 1
	_ = m.startScan()
	if m.scanSeq != 2 {
		t.Fatalf("expected scanSeq=2, got %d", m.scanSeq)
	}

	next, _ := m.Update(scanMsg{seq: 2, snapshot: newSnap})
	m = next.(Model)
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("expected only port 5432 after newer scan, got %+v", m.visible)
	}

	next, _ = m.Update(scanMsg{seq: 1, snapshot: oldSnap})
	m = next.(Model)
	if len(m.visible) != 1 || m.visible[0].Port != 5432 {
		t.Fatalf("stale scan restored killed process: %+v", m.visible)
	}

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

	m := New(Options{Scanner: sc, ConfigPath: filepath.Join(t.TempDir(), "config.json")})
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

	next, _ := m.Update(keyRune('x'))
	m = next.(Model)
	if m.mode != modeConfirmKill {
		t.Fatalf("expected modeConfirmKill, got %v", m.mode)
	}

	next, cmd := m.Update(keySpecial(tea.KeyEnter))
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
	if !strings.Contains(m.lastCmd, "kill -TERM 1001") {
		t.Fatalf("expected lastCmd to record real kill command, got %q", m.lastCmd)
	}
}

func TestKillModalBlocksAmbiguousContainerAndCyclesExtraPIDs(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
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

	if !strings.Contains(viewString(m), "9002") || !strings.Contains(viewString(m), "Container ambíguo") {
		t.Fatalf("expected inspector to show extra PID and ambiguity warning:\n%s", viewString(m))
	}

	next, _ := m.Update(keyRune('x'))
	m = next.(Model)
	if m.killDocker {
		t.Fatal("killDocker must stay false when container association is ambiguous")
	}
	if !strings.Contains(viewString(m), "ambígua") || !strings.Contains(viewString(m), "1/2") {
		t.Fatalf("expected modal ambiguity warning and owner switcher:\n%s", viewString(m))
	}

	next, _ = m.Update(keySpecial(tea.KeyTab))
	m = next.(Model)
	if m.killTarget.Process.PID != 9002 {
		t.Fatalf("expected tab to switch owner to 9002, got %d", m.killTarget.Process.PID)
	}

	next, _ = m.Update(keySpecial(tea.KeyEnter))
	m = next.(Model)
	if !strings.Contains(m.toast, "ambígua") {
		t.Fatalf("expected ambiguity toast, got %q", m.toast)
	}
}

func TestKillModalPreviewMatchesPlanAndShowsTreeWarning(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 130
	m.height = 36
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	next, _ := m.Update(keyRune('x'))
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
	modal := viewString(m)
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
	m.scanning = false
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
		view := viewString(modelState)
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
		m.resizeViewports()
		m.mode = modeNormal
		m.query = ""
		m.clampScroll()
		m.syncInspector()
		assertBounds("normal", m)

		m.mode = modeSearch
		m.query = "3000"
		m.searchInput.SetValue("3000")
		m.recomputeVisible()
		assertBounds("search", m)

		m.query = ""
		m.searchInput.SetValue("")
		m.recomputeVisible()
		m.openHelpModal()
		assertBounds("help", m)

		m.openInspectModal()
		assertBounds("inspect", m)

		m.mode = modeFreePorts
		m.freeLoading = false
		m.freeList = []int{3001, 3002}
		assertBounds("free", m)

		m.mode = modeDiff
		m.syncDiffModal()
		assertBounds("diff", m)

		m.openThemeModal()
		assertBounds("theme", m)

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
		m := New(Options{Scanner: sc, ConfigPath: filepath.Join(t.TempDir(), "config.json")})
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

		next, _ := m.Update(keyRune('x'))
		m = next.(Model)
		view := viewString(m)
		if strings.Contains(view, "enter/s/y") || strings.Contains(view, "confirmar") {
			t.Fatalf("blocked modal for PID %d must hide confirm hint:\n%s", pid, view)
		}

		for _, k := range []rune{'f', 't', 'd'} {
			next, _ = m.Update(keyRune(k))
			m = next.(Model)
			if m.killForce || m.killTree || m.killDocker {
				t.Fatalf("toggle %q must be disabled while blocked (PID %d)", string(k), pid)
			}
		}

		next, _ = m.Update(keySpecial(tea.KeyEnter))
		m = next.(Model)
		if m.mode != modeNormal || called || m.toastLevel != toastWarning || m.toast == "" {
			t.Fatalf("blocked confirm for PID %d failed: mode=%v called=%v level=%v toast=%q", pid, m.mode, called, m.toastLevel, m.toast)
		}
	}
}

func TestTabSelectionPreservationAndHideSystemAcrossTabs(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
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

	next, _ := m.Update(keySpecial(tea.KeyDown))
	m = next.(Model)
	if sel, ok := m.selectedEntry(); !ok || sel.Port != 5432 {
		t.Fatalf("expected 5432 selected, got %+v", sel)
	}

	// Switch to TCP tab (6) — 5432 remains selected.
	next, _ = m.Update(keyRune('6'))
	m = next.(Model)
	if sel, ok := m.selectedEntry(); !ok || sel.Port != 5432 {
		t.Fatalf("expected 5432 preserved on TCP tab, got %+v", sel)
	}

	next, _ = m.Update(keyRune('u'))
	m = next.(Model)
	if len(m.visible) != 2 || m.countForTab(model.CatTCP) != 2 {
		t.Fatalf("expected hideSystem to hide unknown TCP port 22, visible=%d count=%d", len(m.visible), m.countForTab(model.CatTCP))
	}

	next, _ = m.Update(keyRune('7'))
	m = next.(Model)
	if len(m.visible) != 0 || m.countForTab(model.CatUDP) != 0 {
		t.Fatalf("expected hideSystem to hide unknown UDP port 53, visible=%d count=%d", len(m.visible), m.countForTab(model.CatUDP))
	}

	next, _ = m.Update(keyRune('8'))
	m = next.(Model)
	next, _ = m.Update(keyRune('u'))
	m = next.(Model)
	if !m.hideSystem || !strings.Contains(m.toast, "Sistema") {
		t.Fatalf("expected hideSystem unchanged and info toast on Sistema tab, hide=%v toast=%q", m.hideSystem, m.toast)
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
	if !strings.Contains(viewString(m), "Nenhuma porta livre encontrada") {
		t.Fatalf("expected empty non-loading message:\n%s", viewString(m))
	}

	next, _ := m.Update(freePortsMsg{start: 3000, ports: []int{3001, 3002, 3003}})
	m = next.(Model)
	next, _ = m.Update(keySpecial(tea.KeyDown))
	m = next.(Model)
	if m.freeCursor != 1 {
		t.Fatalf("expected freeCursor=1, got %d", m.freeCursor)
	}
	// Pin selected free port 3002 with p.
	next, _ = m.Update(keyRune('p'))
	m = next.(Model)
	if !m.cfg.PinnedSet()[3002] || !strings.Contains(viewString(m), "★") {
		t.Fatalf("expected port 3002 pinned in modal:\n%s", viewString(m))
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

	// Open diff modal with d.
	next, _ := m.Update(keyRune('d'))
	m = next.(Model)
	if m.mode != modeDiff || !strings.Contains(viewString(m), "Nenhuma referência salva") {
		t.Fatalf("expected empty diff prompt:\n%s", viewString(m))
	}

	next, _ = m.Update(keyRune('s'))
	m = next.(Model)
	if m.diffBaseline == nil || !strings.Contains(viewString(m), "Nenhuma alteração detectada") {
		t.Fatalf("expected clean baseline after save:\n%s", viewString(m))
	}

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
	diffView := viewString(m)
	if !strings.Contains(diffView, "local -> rede") || !strings.Contains(diffView, "5173") {
		t.Fatalf("expected live escalation and added port in diff modal:\n%s", diffView)
	}

	next, _ = m.Update(keyRune('d'))
	m = next.(Model)
	if m.diffBaseline != nil || !strings.Contains(viewString(m), "Nenhuma referência salva") {
		t.Fatalf("expected baseline deleted:\n%s", viewString(m))
	}
}

func TestInspectModalClosedEntryFallback(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 80
	m.height = 18
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	next, _ := m.Update(keyRune('i'))
	m = next.(Model)
	if m.mode != modeInspectModal {
		t.Fatalf("expected modeInspectModal, got %v", m.mode)
	}

	m.applySnapshot(model.Snapshot{Source: "ss", Timestamp: time.Now()})
	if !strings.Contains(viewString(m), "Porta encerrada.") {
		t.Fatalf("expected safe closed-entry fallback:\n%s", viewString(m))
	}
}

func TestCopyClipboardIsAsyncAndUsesBubbleTeaV2(t *testing.T) {
	m := New(Options{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	m.width = 120
	m.height = 30
	m.loading = false
	m.applySnapshot(sampleSnapshot())

	next, cmd := m.Update(keyRune('c'))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected async clipboard command batch")
	}
	bm, ok := cmd().(tea.BatchMsg)
	if !ok || len(bm) != 2 {
		t.Fatalf("expected tea.BatchMsg with 2 commands (SetClipboard + native), got %T len=%d", cmd(), len(bm))
	}
	if got := fmt.Sprintf("%T", bm[0]()); got != "tea.setClipboardMsg" {
		t.Fatalf("expected first cmd to emit tea.setClipboardMsg, got %s", got)
	}
	next, _ = m.Update(clipboardDoneMsg{label: "http://localhost:3000 copiado", tool: "osc52"})
	m = next.(Model)
	if m.toast != "http://localhost:3000 copiado" || m.toastLevel != toastSuccess {
		t.Fatalf("unexpected toast after clipboardDoneMsg: %q level=%v", m.toast, m.toastLevel)
	}
}
