package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"gatewatch/internal/model"
)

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
	if !strings.Contains(view, "gatewatch") || !strings.Contains(view, "3000") || !strings.Contains(view, "app-postgres") {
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
	if !strings.Contains(modalView, "Liberar porta 5432/TCP?") || !strings.Contains(modalView, "docker stop app-postgres") {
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
	if m.mode != modeHelp || !strings.Contains(m.View(), "Atalhos do Gatewatch") {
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
