package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"gatewatch/internal/model"
)

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Carregando gatewatch..."
	}

	var sections []string
	sections = append(sections, m.renderHeader())
	sections = append(sections, m.renderTabs())

	if m.mode == modeSearch || m.query != "" {
		sections = append(sections, m.renderSearchBar())
	}

	if freePinned := m.freePinnedPorts(); len(freePinned) > 0 {
		strs := make([]string, len(freePinned))
		for i, p := range freePinned {
			strs[i] = strconv.Itoa(p)
		}
		line := m.theme.muted.Render("  Fixadas livres: ") + m.theme.green.Render(strings.Join(strs, " · "))
		sections = append(sections, line)
	}

	// Main workspace (split side-by-side when wide enough)
	sideBySide := m.width >= 112
	if sideBySide {
		inspectorW := 42
		tableW := m.width - inspectorW - 1
		tableView := m.renderTable(tableW)
		inspectorView := m.renderInspectorPanel(inspectorW)
		sections = append(sections, lipgloss.JoinHorizontal(lipgloss.Top, tableView, " ", inspectorView))
	} else {
		sections = append(sections, m.renderTable(m.width))
	}

	sections = append(sections, m.renderStatusLine())
	sections = append(sections, m.renderFooter(sideBySide))

	base := strings.Join(sections, "\n")

	// Overlay modals centered over the base view.
	switch m.mode {
	case modeConfirmKill:
		return m.placeOverlay(m.renderKillModal())
	case modeInspectModal:
		return m.placeOverlay(m.renderInspectModal())
	case modeFreePorts:
		return m.placeOverlay(m.renderFreePortsModal())
	case modeHelp:
		return m.placeOverlay(m.renderHelpModal())
	}

	return base
}

func (m Model) placeOverlay(modal string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal,
		lipgloss.WithWhitespaceChars(" "),
	)
}

func (m Model) renderHeader() string {
	title := m.theme.appTitle.Render("gatewatch")

	dot := m.theme.liveDot.Render("● ao vivo")
	if m.paused {
		dot = m.theme.pausedDot.Render("○ pausado")
	}

	devCount, dockerCount := 0, 0
	for _, e := range m.all {
		if e.Category == model.CatDev {
			devCount++
		}
		if e.Container != nil {
			dockerCount++
		}
	}

	summary := fmt.Sprintf("%d portas", len(m.all))
	if devCount > 0 {
		summary += fmt.Sprintf("  ·  %d dev", devCount)
	}
	if dockerCount > 0 {
		summary += fmt.Sprintf("  ·  %d docker", dockerCount)
	}
	sortDir := "↑"
	if m.sortDesc {
		sortDir = "↓"
	}
	right := m.theme.muted.Render(fmt.Sprintf("%s  ·  ordem %s %s  ·  ", summary, m.sortMode.Label(), sortDir)) + dot

	left := " " + title
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 1
	if gap < 2 {
		gap = 2
	}
	row := left + strings.Repeat(" ", gap) + right
	rule := m.theme.headerRule.Render(strings.Repeat("─", maxInt(m.width, 10)))
	return row + "\n" + rule
}

func (m Model) renderTabs() string {
	var parts []string
	for i, t := range defaultTabs {
		count := m.countForTab(t.cat)
		label := fmt.Sprintf("%s %d", t.label, count)
		if i == m.activeTab {
			parts = append(parts, m.theme.tabActive.Render(label))
		} else {
			parts = append(parts, m.theme.tabInactive.Render(label))
		}
	}
	return " " + strings.Join(parts, m.theme.muted.Render("   "))
}

func (m Model) countForTab(cat model.Category) int {
	n := 0
	for _, e := range m.all {
		switch cat {
		case model.CatAll:
			n++
		case model.CatDev:
			if e.Category == model.CatDev {
				n++
			}
		case model.CatDocker:
			if e.Container != nil {
				n++
			}
		case model.CatPinned:
			if e.Pinned {
				n++
			}
		case model.CatTCP:
			if e.Protocol == model.ProtoTCP {
				n++
			}
		case model.CatUDP:
			if e.Protocol == model.ProtoUDP {
				n++
			}
		case model.CatSystem:
			if e.Category == model.CatSystem {
				n++
			}
		}
	}
	return n
}

func (m Model) renderSearchBar() string {
	cursor := ""
	if m.mode == modeSearch {
		cursor = m.theme.accent.Render("▌")
	}
	hint := ""
	if m.mode == modeSearch {
		hint = m.theme.muted.Render("   (enter aplicar · esc limpar)")
	} else {
		hint = m.theme.muted.Render("   (esc limpar)")
	}
	return " " + m.theme.searchPrompt.Render("/") + " " + m.theme.searchBox.Render(m.query) + cursor + hint
}

func (m Model) renderTable(totalWidth int) string {
	innerW := totalWidth - 4 // border (2) + horizontal padding (2)
	if innerW < 40 {
		innerW = 40
	}
	th := m.tableHeight()

	// Column widths adapt cleanly to available width.
	portW := 8
	protoW := 4
	pidW := 7
	memW := 6
	upW := 7
	showMem := innerW >= 68
	showUp := innerW >= 78
	showService := innerW >= 88
	addrW := 15
	if innerW < 62 {
		addrW = 10
	}
	svcW := 0
	if showService {
		svcW = 13
	}
	fixed := portW + protoW + pidW + addrW + 4 // spacing
	if showMem {
		fixed += memW + 1
	}
	if showUp {
		fixed += upW + 1
	}
	if showService {
		fixed += svcW + 1
	}
	nameW := innerW - fixed
	if nameW < 12 {
		nameW = 12
	}

	var b strings.Builder
	// Header line
	hdr := fmt.Sprintf("%-*s %-*s %-*s %-*s",
		portW, "PORTA",
		protoW, "PROT",
		pidW, "PID",
		nameW, "PROCESSO / CONTAINER",
	)
	if showService {
		hdr += fmt.Sprintf(" %-*s", svcW, "SERVIÇO")
	}
	hdr += fmt.Sprintf(" %-*s", addrW, "ENDEREÇO")
	if showMem {
		hdr += fmt.Sprintf(" %*s", memW, "MEM")
	}
	if showUp {
		hdr += fmt.Sprintf(" %*s", upW, "UPTIME")
	}
	b.WriteString(m.theme.tableHeader.Render(truncate(hdr, innerW)))
	b.WriteByte('\n')

	if m.loading {
		b.WriteString("\n" + m.theme.muted.Render("  Escaneando portas em escuta..."))
		return m.theme.panelFocused.Width(totalWidth - 2).Height(th + 2).Render(b.String())
	}

	if len(m.visible) == 0 {
		msg := "  Nenhuma porta encontrada para este filtro."
		if m.query != "" {
			msg = fmt.Sprintf("  Nenhuma porta corresponde a \"%s\".", m.query)
		}
		b.WriteString("\n" + m.theme.muted.Render(msg))
		return m.theme.panelFocused.Width(totalWidth - 2).Height(th + 2).Render(b.String())
	}

	end := m.offset + th
	if end > len(m.visible) {
		end = len(m.visible)
	}

	for i := m.offset; i < end; i++ {
		e := m.visible[i]
		selected := i == m.cursor

		marker := " "
		if e.Pinned {
			marker = "★"
		} else if e.IsNew {
			marker = "+"
		}
		portText := fmt.Sprintf("%s%-*d", marker, portW-1, e.Port)
		protoText := fmt.Sprintf("%-*s", protoW, strings.ToUpper(string(e.Protocol)))
		pidText := "-"
		if e.Process.PID > 0 {
			pidText = strconv.Itoa(e.Process.PID)
		}
		pidCol := fmt.Sprintf("%-*s", pidW, pidText)
		name := e.DisplayName()
		if e.Container != nil {
			name = "◈ " + name
		}
		nameCol := fmt.Sprintf("%-*s", nameW, truncate(name, nameW))
		addr := e.Address
		if e.IsWildcard() {
			addr = addr + " (pub)"
		}
		addrCol := fmt.Sprintf("%-*s", addrW, truncate(addr, addrW))

		line := fmt.Sprintf("%s %s %s %s", portText, protoText, pidCol, nameCol)
		if showService {
			svc := e.Service
			if svc == "" {
				svc = "-"
			}
			line += fmt.Sprintf(" %-*s", svcW, truncate(svc, svcW))
		}
		line += " " + addrCol
		if showMem {
			line += fmt.Sprintf(" %*s", memW, model.FormatMemory(e.Process.MemoryKB))
		}
		if showUp {
			up := e.Process.Uptime
			if up == "" {
				up = "-"
			}
			line += fmt.Sprintf(" %*s", upW, truncate(up, upW))
		}

		if selected {
			b.WriteString(m.theme.rowSelected.Width(innerW).Render(truncate(line, innerW)))
		} else {
			// Colorize port subtly on non-selected rows
			styledPort := m.theme.port.Render(portText)
			if e.Pinned {
				styledPort = m.theme.amber.Render(portText)
			} else if e.IsNew {
				styledPort = m.theme.green.Render(portText)
			}
			rest := line[len(portText):]
			if e.Container != nil {
				b.WriteString(styledPort + m.theme.amber.Render(rest))
			} else if e.IsNew {
				b.WriteString(styledPort + m.theme.rowNew.Render(rest))
			} else {
				b.WriteString(styledPort + m.theme.rowNormal.Render(rest))
			}
		}
		if i < end-1 {
			b.WriteByte('\n')
		}
	}

	return m.theme.panelFocused.Width(totalWidth - 2).Height(th + 2).Render(b.String())
}

func (m Model) renderInspectorPanel(width int) string {
	th := m.tableHeight()
	innerW := width - 4
	e, ok := m.selectedEntry()
	if !ok {
		return m.theme.panel.Width(width - 2).Height(th + 2).Render(m.theme.muted.Render("Selecione uma porta\npara inspecionar."))
	}
	return m.theme.panel.Width(width - 2).Height(th + 2).Render(m.formatDetails(e, innerW))
}

func (m Model) formatDetails(e model.PortEntry, width int) string {
	valW := maxInt(width-12, 16)
	kv := func(label, val string) string {
		if val == "" {
			val = "-"
		}
		return m.theme.inspectorLabel.Render(label) + m.theme.inspectorVal.Render(truncate(val, valW))
	}

	var lines []string
	title := fmt.Sprintf("Porta %d/%s", e.Port, strings.ToUpper(string(e.Protocol)))
	if e.Service != "" {
		title += " · " + e.Service
	}
	lines = append(lines, m.theme.bright.Render(title))
	lines = append(lines, m.theme.headerRule.Render(strings.Repeat("─", maxInt(width, 10))))

	bindLabel := e.Address
	if e.IsWildcard() {
		bindLabel += " (exposta)"
	} else {
		bindLabel += " (local)"
	}
	lines = append(lines, kv("Bind", bindLabel))
	lines = append(lines, kv("URL", e.URL()))

	if e.Container != nil {
		lines = append(lines, "")
		lines = append(lines, m.theme.amber.Bold(true).Render("Container ("+e.Container.Runtime+")"))
		lines = append(lines, kv("Nome", e.Container.Name))
		lines = append(lines, kv("Imagem", e.Container.Image))
		lines = append(lines, kv("Status", e.Container.Status))
		if e.Container.Project != "" {
			lines = append(lines, kv("Compose", e.Container.Project))
		}
	}

	lines = append(lines, "")
	lines = append(lines, m.theme.bright.Render("Processo"))
	pidStr := "indisponível"
	if e.Process.PID > 0 {
		pidStr = strconv.Itoa(e.Process.PID)
	}
	lines = append(lines, kv("PID", pidStr))
	lines = append(lines, kv("Nome", e.Process.Name))
	if e.Process.PPID > 0 {
		parent := strconv.Itoa(e.Process.PPID)
		if e.Process.ParentName != "" {
			parent += " (" + e.Process.ParentName + ")"
		}
		lines = append(lines, kv("Pai", parent))
	}
	if len(e.Process.Children) > 0 {
		lines = append(lines, kv("Filhos", fmt.Sprintf("%d processo(s)", len(e.Process.Children))))
	}
	lines = append(lines, kv("Usuário", e.Process.User))
	lines = append(lines, kv("Memória", model.FormatMemory(e.Process.MemoryKB)))
	lines = append(lines, kv("Uptime", e.Process.Uptime))

	if e.Process.CWD != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.inspectorLabel.Render("Diretório"))
		lines = append(lines, wrapText(e.Process.CWD, width))
	}
	if e.Process.Cmdline != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.inspectorLabel.Render("Comando"))
		lines = append(lines, m.theme.muted.Render(wrapText(truncate(e.Process.Cmdline, width*3), width)))
	}
	if e.Process.IsSystem && e.Process.DangerWhy != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.amber.Render("Aviso: "+e.Process.DangerWhy))
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderStatusLine() string {
	if m.toast != "" {
		switch m.toastLevel {
		case toastSuccess:
			return " " + m.theme.toastOk.Render(m.toast)
		case toastWarning:
			return " " + m.theme.toastWarn.Render(m.toast)
		case toastError:
			return " " + m.theme.toastErr.Render(m.toast)
		default:
			return " " + m.theme.accent.Render(m.toast)
		}
	}
	if m.lastErr != "" {
		return " " + m.theme.toastErr.Render("erro: "+m.lastErr)
	}
	if m.snapshot.Warning != "" {
		return " " + m.theme.muted.Render(m.snapshot.Warning)
	}
	if m.snapshot.Source != "" {
		return " " + m.theme.muted.Render(fmt.Sprintf("fonte: %s · atualizado %s", m.snapshot.Source, m.snapshot.Timestamp.Format("15:04:05")))
	}
	return " "
}

func (m Model) renderFooter(sideBySide bool) string {
	hint := func(k, desc string) string {
		return m.theme.keyCap.Render(k) + " " + m.theme.footerText.Render(desc)
	}
	items := []string{
		hint("/", "buscar"),
		hint("tab", "filtro"),
		hint("x", "parar"),
		hint("X", "forçar"),
		hint("f", "fixar"),
		hint("c", "copiar"),
		hint("n", "livre"),
		hint("s", "ordenar"),
		hint("p", "pausar"),
		hint("?", "ajuda"),
		hint("q", "sair"),
	}
	if !sideBySide {
		items = append([]string{hint("enter", "detalhes")}, items...)
	}
	return " " + strings.Join(items, m.theme.muted.Render("  ·  "))
}

func (m Model) renderKillModal() string {
	e := m.killTarget
	modeText := "SIGTERM (gracioso)"
	if m.killDocker && e.Container != nil {
		if m.killForce {
			modeText = "docker kill " + e.Container.Name
		} else {
			modeText = "docker stop " + e.Container.Name
		}
	} else if m.killForce {
		modeText = "SIGKILL (forçado)"
	}
	if !m.killDocker && m.killTree {
		modeText += " + filhos"
	}

	var b strings.Builder
	b.WriteString(m.theme.red.Bold(true).Render(fmt.Sprintf("Liberar porta %d/%s?", e.Port, strings.ToUpper(string(e.Protocol)))))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("Alvo:  %s\n", m.theme.bright.Render(e.DisplayName())))
	if e.Process.PID > 0 {
		b.WriteString(fmt.Sprintf("PID:   %d\n", e.Process.PID))
	}
	if e.Process.CWD != "" {
		b.WriteString(fmt.Sprintf("Dir:   %s\n", truncate(e.Process.CWD, 52)))
	}
	b.WriteString(fmt.Sprintf("Ação:  %s\n", m.theme.amber.Render(modeText)))

	if e.Process.IsSystem && e.Process.DangerWhy != "" {
		b.WriteString("\n" + m.theme.red.Render("Atenção: processo de sistema ("+e.Process.DangerWhy+")") + "\n")
	}

	b.WriteString("\n")
	actions := []string{
		m.theme.keyCap.Render("enter/y") + " confirmar",
		m.theme.keyCap.Render("f") + " força",
	}
	if e.Container != nil {
		actions = append(actions, m.theme.keyCap.Render("d")+" docker")
	} else {
		actions = append(actions, m.theme.keyCap.Render("t")+" árvore")
	}
	actions = append(actions, m.theme.keyCap.Render("esc")+" cancelar")
	b.WriteString(m.theme.muted.Render(strings.Join(actions, "  ·  ")))

	w := minInt(maxInt(m.width-6, 48), 66)
	return m.theme.modalDanger.Width(w).Render(b.String())
}

func (m Model) renderInspectModal() string {
	e, ok := m.selectedEntry()
	if !ok {
		return ""
	}
	w := minInt(maxInt(m.width-8, 48), 76)
	body := m.formatDetails(e, w-6)
	body += "\n\n" + m.theme.muted.Render("x parar  ·  X forçar  ·  c copiar URL  ·  C copiar cmd  ·  esc fechar")
	return m.theme.modalInfo.Width(w).Render(body)
}

func (m Model) renderFreePortsModal() string {
	var b strings.Builder
	b.WriteString(m.theme.bright.Render(fmt.Sprintf("Próximas portas livres (a partir de %d)", m.freeStart)))
	b.WriteString("\n\n")
	if len(m.freeList) == 0 {
		b.WriteString(m.theme.muted.Render("Buscando..."))
	} else {
		for i, p := range m.freeList {
			prefix := "  "
			if i == 0 {
				prefix = "→ "
			}
			b.WriteString(m.theme.green.Bold(i == 0).Render(fmt.Sprintf("%s%d  (http://localhost:%d)", prefix, p, p)))
			b.WriteByte('\n')
		}
	}
	b.WriteString("\n" + m.theme.muted.Render("c copiar primeira  ·  +/- faixa  ·  r atualizar  ·  esc fechar"))
	return m.theme.modalInfo.Width(54).Render(b.String())
}

func (m Model) renderHelpModal() string {
	rows := [][2]string{
		{"j / k / ↑ / ↓", "Navegar na lista"},
		{"tab / shift+tab / 1-7", "Alternar abas de filtro"},
		{"/", "Buscar por porta, PID, nome, dir ou container"},
		{"enter", "Abrir detalhes (em terminais estreitos)"},
		{"x / delete", "Parar processo ou container (SIGTERM / docker stop)"},
		{"X / K", "Forçar encerramento (SIGKILL / docker kill)"},
		{"f", "Fixar / desafixar porta na watchlist"},
		{"c / C / Y", "Copiar URL / comando / PID"},
		{"n", "Encontrar próximas portas livres"},
		{"s / S", "Trocar campo / inverter ordenação"},
		{"p / espaço", "Pausar ou retomar atualização automática"},
		{"r", "Atualizar imediatamente"},
		{"q / ctrl+c", "Sair"},
	}
	var b strings.Builder
	b.WriteString(m.theme.bright.Render("Atalhos do Gatewatch"))
	b.WriteString("\n\n")
	for _, r := range rows {
		b.WriteString(m.theme.keyCap.Width(24).Render(r[0]) + m.theme.text.Render(r[1]) + "\n")
	}
	b.WriteString("\n" + m.theme.muted.Render("Pressione esc ou ? para fechar"))
	return m.theme.modalInfo.Width(68).Render(b.String())
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func wrapText(s string, width int) string {
	if width <= 4 || len([]rune(s)) <= width {
		return s
	}
	var out strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i += width {
		end := i + width
		if end > len(runes) {
			end = len(runes)
		}
		if i > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(string(runes[i:end]))
	}
	return out.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
