package tui

import "charm.land/bubbles/v2/key"

type keyMap struct {
	Up         key.Binding
	Down       key.Binding
	Top        key.Binding
	Bottom     key.Binding
	PageUp     key.Binding
	PageDown   key.Binding
	HalfUp     key.Binding
	HalfDown   key.Binding
	InspUp     key.Binding
	InspDown   key.Binding
	NextTab    key.Binding
	PrevTab    key.Binding
	Search     key.Binding
	Kill       key.Binding
	ForceKill  key.Binding
	Pin        key.Binding
	Diff       key.Binding
	Inspect    key.Binding
	FreePorts  key.Binding
	Sort       key.Binding
	SortDir    key.Binding
	HideSystem key.Binding
	Pause      key.Binding
	Refresh    key.Binding
	CopyURL    key.Binding
	CopyCmd    key.Binding
	CopyPID    key.Binding
	Theme      key.Binding
	Help       key.Binding
	Quit       key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Up:         key.NewBinding(key.WithKeys("up"), key.WithHelp("↑", "subir")),
		Down:       key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "descer")),
		Top:        key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "início")),
		Bottom:     key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "fim")),
		PageUp:     key.NewBinding(key.WithKeys("pgup"), key.WithHelp("PgUp", "página acima")),
		PageDown:   key.NewBinding(key.WithKeys("pgdown"), key.WithHelp("PgDn", "página abaixo")),
		HalfUp:     key.NewBinding(key.WithKeys("ctrl+u"), key.WithHelp("Ctrl+U", "meia página acima")),
		HalfDown:   key.NewBinding(key.WithKeys("ctrl+d"), key.WithHelp("Ctrl+D", "meia página abaixo")),
		InspUp:     key.NewBinding(key.WithKeys("K"), key.WithHelp("K", "rolar inspetor acima")),
		InspDown:   key.NewBinding(key.WithKeys("J"), key.WithHelp("J", "rolar inspetor abaixo")),
		NextTab:    key.NewBinding(key.WithKeys("tab", "l", "right"), key.WithHelp("Tab/→", "próxima aba")),
		PrevTab:    key.NewBinding(key.WithKeys("shift+tab", "left"), key.WithHelp("Shift+Tab/←", "aba anterior")),
		Search:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "buscar")),
		Kill:       key.NewBinding(key.WithKeys("x", "k", "delete"), key.WithHelp("x/k", "liberar porta")),
		ForceKill:  key.NewBinding(key.WithKeys("X"), key.WithHelp("X", "forçar (SIGKILL)")),
		Pin:        key.NewBinding(key.WithKeys("p", "f"), key.WithHelp("p", "fixar/desafixar")),
		Diff:       key.NewBinding(key.WithKeys("d", "b"), key.WithHelp("d", "comparar diff")),
		Inspect:    key.NewBinding(key.WithKeys("enter", "i"), key.WithHelp("Enter/i", "inspecionar")),
		FreePorts:  key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "portas livres")),
		Sort:       key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "ordenar")),
		SortDir:    key.NewBinding(key.WithKeys("S"), key.WithHelp("S", "inverter ordem")),
		HideSystem: key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "ocultar sistema")),
		Pause:      key.NewBinding(key.WithKeys("space", "P"), key.WithHelp("Espaço", "pausar/retomar")),
		Refresh:    key.NewBinding(key.WithKeys("r", "R", "f5"), key.WithHelp("r/R/F5", "atualizar")),
		CopyURL:    key.NewBinding(key.WithKeys("c", "y"), key.WithHelp("c", "copiar URL")),
		CopyCmd:    key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "copiar comando")),
		CopyPID:    key.NewBinding(key.WithKeys("Y"), key.WithHelp("Y", "copiar PID")),
		Theme:      key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "escolher tema")),
		Help:       key.NewBinding(key.WithKeys("h", "?"), key.WithHelp("h/?", "ajuda")),
		Quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "sair")),
	}
}
