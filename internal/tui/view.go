package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"havn/internal/model"
)

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Carregando havn..."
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
		line := m.theme.muted.Render("  Fixadas livres: ") + m.theme.aurora.Render(strings.Join(strs, " · "))
		sections = append(sections, line)
	}

	// Main workspace: side-by-side table + inspector on wide terminals.
	sideBySide := m.width >= 110
	if sideBySide {
		inspectorW := 44
		if m.width >= 150 {
			inspectorW = 50
		}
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
	brand := m.theme.brand.Render("havn") + m.theme.dim.Render("  ·  ") + m.theme.brandSub.Render("porto local")

	dot := m.theme.liveDot.Render("● ao vivo")
	if m.paused {
		dot = m.theme.pausedDot.Render("○ pausado")
	}

	left := " " + brand
	right := dot
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 1
	if gap < 2 {
		gap = 2
	}
	titleRow := left + strings.Repeat(" ", gap) + right

	// Compact KPI / summary row with clear semantic glyphs (no decorative pills).
	devCount, dockerCount, infraCount, sysCount, hiddenCount := 0, 0, 0, 0, 0
	for _, e := range m.all {
		if e.Process.Unknown {
			hiddenCount++
		}
		switch {
		case e.Container != nil:
			dockerCount++
		case e.Category == model.CatDev:
			devCount++
		case e.Category == model.CatInfra:
			infraCount++
		default:
			sysCount++
		}
	}

	stats := []string{
		m.theme.bright.Render(fmt.Sprintf("%d", len(m.all))) + m.theme.muted.Render(" abertas"),
		m.theme.fjord.Render("◆") + " " + m.theme.text.Render(fmt.Sprintf("%d dev", devCount)),
		m.theme.amber.Render("◈") + " " + m.theme.text.Render(fmt.Sprintf("%d docker", dockerCount)),
		m.theme.aurora.Render("●") + " " + m.theme.text.Render(fmt.Sprintf("%d infra", infraCount)),
		m.theme.muted.Render(fmt.Sprintf("○ %d sistema", sysCount)),
	}
	if hiddenCount > 0 {
		if m.hideSystem {
			stats = append(stats, m.theme.amber.Render(fmt.Sprintf("%d ocultas (u)", hiddenCount)))
		} else {
			stats = append(stats, m.theme.dim.Render(fmt.Sprintf("%d sem PID", hiddenCount)))
		}
	}
	sortDir := "↑"
	if m.sortDesc {
		sortDir = "↓"
	}
	statLeft := " " + strings.Join(stats, m.theme.dim.Render("   "))
	statRight := m.theme.muted.Render(fmt.Sprintf("ordem %s %s", m.sortMode.Label(), sortDir))
	statGap := m.width - lipgloss.Width(statLeft) - lipgloss.Width(statRight) - 1
	if statGap < 2 {
		statGap = 2
	}
	statRow := statLeft + strings.Repeat(" ", statGap) + statRight

	rule := m.theme.headerRule.Render(strings.Repeat("─", maxInt(m.width, 10)))
	return titleRow + "\n" + statRow + "\n" + rule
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
	return " " + strings.Join(parts, m.theme.dim.Render("   "))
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
		case model.CatInfra:
			if e.Category == model.CatInfra {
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
		cursor = m.theme.fjord.Render("▌")
	}
	hint := m.theme.muted.Render("   (esc limpar)")
	if m.mode == modeSearch {
		hint = m.theme.muted.Render("   (enter aplicar · esc limpar)")
	}
	return " " + m.theme.searchPrompt.Render("/") + " " + m.theme.searchBox.Render(m.query) + cursor + hint
}

func (m Model) renderTable(totalWidth int) string {
	innerW := totalWidth - 4
	if innerW < 40 {
		innerW = 40
	}
	th := m.tableHeight()

	// Responsive columns focused on clarity: "O QUE É" first, process/PID/alcance right after.
	portW := 8 // glyph + space + 5 digits
	protoW := 4
	pidW := 6
	procW := 14
	scopeW := 7
	memW := 6
	upW := 6

	showProc := innerW >= 72
	showScope := innerW >= 62
	showMem := innerW >= 84
	showUp := innerW >= 92
	if !showProc {
		procW = 0
	}
	if !showScope {
		scopeW = 0
	}

	fixed := portW + protoW + pidW + 3
	if showProc {
		fixed += procW + 1
	}
	if showScope {
		fixed += scopeW + 1
	}
	if showMem {
		fixed += memW + 1
	}
	if showUp {
		fixed += upW + 1
	}
	whatW := innerW - fixed
	if whatW < 14 {
		whatW = 14
	}

	var b strings.Builder
	hdr := fmt.Sprintf("%-*s %-*s %-*s",
		portW, "PORTA",
		protoW, "PROT",
		whatW, "O QUE É",
	)
	if showProc {
		hdr += fmt.Sprintf(" %-*s", procW, "PROCESSO")
	}
	hdr += fmt.Sprintf(" %-*s", pidW, "PID")
	if showScope {
		hdr += fmt.Sprintf(" %-*s", scopeW, "ALCANCE")
	}
	if showMem {
		hdr += fmt.Sprintf(" %*s", memW, "MEM")
	}
	if showUp {
		hdr += fmt.Sprintf(" %*s", upW, "UPTIME")
	}
	b.WriteString(m.theme.tableHeader.Render(truncate(hdr, innerW)))
	b.WriteByte('\n')

	if m.loading {
		b.WriteString("\n" + m.theme.muted.Render("  Escaneando portas locais..."))
		return m.theme.panelFocused.Width(totalWidth - 2).Height(th + 2).Render(b.String())
	}

	if len(m.visible) == 0 {
		msg := "  Nenhuma porta encontrada para este filtro."
		if m.query != "" {
			msg = fmt.Sprintf("  Nenhuma porta corresponde a \"%s\".", m.query)
		} else if m.hideSystem {
			msg = "  Nenhuma porta de usuário aberta (pressione u para ver sistema)."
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

		glyph, glyphStyle, portStyle := m.rowGlyphAndStyle(e)
		portText := fmt.Sprintf("%s %-*d", glyph, portW-2, e.Port)
		protoText := fmt.Sprintf("%-*s", protoW, strings.ToUpper(string(e.Protocol)))
		whatCol := fmt.Sprintf("%-*s", whatW, truncate(buildWhatLabel(e), whatW))

		line := fmt.Sprintf("%s %s %s", portText, protoText, whatCol)
		if showProc {
			procLabel := e.Process.Name
			if procLabel == "" {
				procLabel = "protegido"
			}
			line += fmt.Sprintf(" %-*s", procW, truncate(procLabel, procW))
		}
		pidText := "-"
		if e.Process.PID > 0 {
			pidText = strconv.Itoa(e.Process.PID)
		}
		line += fmt.Sprintf(" %-*s", pidW, pidText)
		if showScope {
			line += fmt.Sprintf(" %-*s", scopeW, e.Exposure())
		}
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
			rest := line[len(portText):]
			restStyle := m.theme.rowNormal
			if e.IsNew {
				restStyle = m.theme.rowNew
			} else if e.Process.Unknown {
				restStyle = m.theme.rowMuted
			}
			numText := fmt.Sprintf(" %-*d", portW-2, e.Port)
			b.WriteString(glyphStyle.Render(glyph) + portStyle.Render(numText) + restStyle.Render(rest))
		}
		if i < end-1 {
			b.WriteByte('\n')
		}
	}

	return m.theme.panelFocused.Width(totalWidth - 2).Height(th + 2).Render(b.String())
}

func (m Model) rowGlyphAndStyle(e model.PortEntry) (string, lipgloss.Style, lipgloss.Style) {
	switch {
	case e.Pinned:
		return "★", m.theme.amber, m.theme.amber.Bold(true)
	case e.IsNew:
		return "+", m.theme.aurora, m.theme.aurora.Bold(true)
	case e.Container != nil:
		return "◈", m.theme.amber, m.theme.fjord.Bold(true)
	case e.Category == model.CatDev:
		return "◆", m.theme.fjord, m.theme.fjord.Bold(true)
	case e.Category == model.CatInfra:
		return "●", m.theme.aurora, m.theme.aurora
	default:
		return "○", m.theme.dim, m.theme.muted
	}
}

// buildWhatLabel produces a clear, human-first description for the "O QUE É" column.
func buildWhatLabel(e model.PortEntry) string {
	if e.Container != nil {
		if e.Service != "" && e.Service != "Docker" {
			return fmt.Sprintf("%s · %s", e.Container.Name, e.Service)
		}
		return e.Container.Name
	}
	if e.Service != "" && e.ProjectHint != "" && e.Category == model.CatDev {
		return fmt.Sprintf("%s · %s", e.Service, e.ProjectHint)
	}
	if e.Service != "" {
		if e.Process.Unknown {
			return e.Service + " (sistema)"
		}
		return e.Service
	}
	if e.Process.Name != "" {
		if e.ProjectHint != "" && e.Category == model.CatDev {
			return fmt.Sprintf("%s · %s", e.Process.Name, e.ProjectHint)
		}
		return e.Process.Name
	}
	return "sistema (sem sudo)"
}

func (m Model) renderInspectorPanel(width int) string {
	th := m.tableHeight()
	innerW := width - 4
	e, ok := m.selectedEntry()
	if !ok {
		return m.theme.panel.Width(width - 2).Height(th + 2).Render(m.theme.muted.Render("Selecione uma porta\npara ver o que ela está rodando."))
	}
	return m.theme.panel.Width(width - 2).Height(th + 2).Render(m.formatDetails(e, innerW))
}

func (m Model) formatDetails(e model.PortEntry, width int) string {
	valW := maxInt(width-11, 16)
	kv := func(label, val string) string {
		if val == "" {
			val = "-"
		}
		return m.theme.inspectorLabel.Render(label) + m.theme.inspectorVal.Render(truncate(val, valW))
	}

	var lines []string
	glyph, gStyle, _ := m.rowGlyphAndStyle(e)
	title := fmt.Sprintf("Porta %d/%s", e.Port, strings.ToUpper(string(e.Protocol)))
	if e.Service != "" {
		title += " · " + e.Service
	}
	lines = append(lines, gStyle.Render(glyph)+" "+m.theme.bright.Render(title))
	if e.Description != "" {
		lines = append(lines, m.theme.muted.Render(wrapText(e.Description, width)))
	}
	lines = append(lines, m.theme.headerRule.Render(strings.Repeat("─", maxInt(width, 10))))

	lines = append(lines, m.theme.inspectorSect.Render("ACESSO"))
	scopeDesc := e.Address + " (" + e.Exposure() + ")"
	if e.IsWildcard() {
		scopeDesc = e.Address + " (exposta na rede)"
	}
	lines = append(lines, kv("Bind", scopeDesc))
	lines = append(lines, kv("URL", e.URL()))

	if e.Container != nil {
		lines = append(lines, "")
		lines = append(lines, m.theme.amber.Bold(true).Render("CONTAINER ("+strings.ToUpper(e.Container.Runtime)+")"))
		lines = append(lines, kv("Nome", e.Container.Name))
		lines = append(lines, kv("Imagem", e.Container.Image))
		lines = append(lines, kv("Status", e.Container.Status))
		if e.Container.Project != "" {
			lines = append(lines, kv("Compose", e.Container.Project))
		}
	}

	if e.ContainerAmbiguous {
		lines = append(lines, "")
		lines = append(lines, m.theme.amber.Bold(true).Render("CONTAINER AMBÍGUO"))
		lines = append(lines, m.theme.muted.Render(wrapText("Múltiplos containers coincidem com este socket; ação Docker automática bloqueada.", width)))
		for _, c := range e.ContainerCandidates {
			if c != nil {
				lines = append(lines, m.theme.muted.Render("  - "+c.Name+" ("+c.ID+")"))
			}
		}
	}

	if e.ProjectHint != "" || e.Process.CWD != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.inspectorSect.Render("ORIGEM"))
		if e.ProjectHint != "" {
			lines = append(lines, kv("Projeto", e.ProjectHint))
		}
		if e.Process.CWD != "" {
			lines = append(lines, m.theme.muted.Render(wrapText(e.Process.CWD, width)))
		}
	}

	lines = append(lines, "")
	lines = append(lines, m.theme.inspectorSect.Render("PROCESSO"))
	if e.Process.PID > 0 {
		lines = append(lines, kv("PID", strconv.Itoa(e.Process.PID)))
		if len(e.ExtraPIDs) > 0 {
			extras := make([]string, len(e.ExtraPIDs))
			for i, p := range e.ExtraPIDs {
				extras[i] = strconv.Itoa(p)
			}
			lines = append(lines, kv("Extras", strings.Join(extras, ", ")))
		}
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
	} else {
		lines = append(lines, m.theme.amber.Render("PID protegido pelo sistema."))
		lines = append(lines, m.theme.muted.Render("Rode: sudo havn"))
	}

	if e.Process.Cmdline != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.inspectorSect.Render("COMANDO"))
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
			return " " + m.theme.fjord.Render(m.toast)
		}
	}
	if m.lastErr != "" {
		return " " + m.theme.toastErr.Render("erro: "+m.lastErr)
	}
	if m.snapshot.Warning != "" {
		return " " + m.theme.muted.Render(m.snapshot.Warning)
	}
	if m.snapshot.Source != "" {
		return " " + m.theme.dim.Render(fmt.Sprintf("fonte: %s · atualizado %s", m.snapshot.Source, m.snapshot.Timestamp.Format("15:04:05")))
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
		hint("u", "sistema"),
		hint("f", "fixar"),
		hint("c", "copiar"),
		hint("n", "livre"),
		hint("s", "ordenar"),
		hint("?", "ajuda"),
		hint("q", "sair"),
	}
	if !sideBySide {
		items = append([]string{hint("enter", "detalhes")}, items...)
	}
	return " " + strings.Join(items, m.theme.dim.Render("  ·  "))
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
	b.WriteString(m.theme.coral.Bold(true).Render(fmt.Sprintf("Liberar porta %d/%s?", e.Port, strings.ToUpper(string(e.Protocol)))))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("Alvo:  %s\n", m.theme.bright.Render(e.DisplayName())))
	if len(m.killOwners) > 1 {
		b.WriteString(fmt.Sprintf("Dono:  %d/%d (use tab para alternar entre os %d donos)\n",
			m.killOwnerIdx+1, len(m.killOwners), len(m.killOwners)))
	}
	if e.Description != "" {
		b.WriteString(fmt.Sprintf("Info:  %s\n", m.theme.muted.Render(truncate(e.Description, 50))))
	}
	if e.Process.PID > 0 {
		b.WriteString(fmt.Sprintf("PID:   %d\n", e.Process.PID))
	}
	if e.Process.CWD != "" {
		b.WriteString(fmt.Sprintf("Dir:   %s\n", truncate(e.Process.CWD, 52)))
	}
	b.WriteString(fmt.Sprintf("Ação:  %s\n", m.theme.amber.Render(modeText)))

	if !m.killDocker && m.killTree {
		if len(m.killTreeInfo.PIDs) > 1 {
			desc := make([]string, len(m.killTreeInfo.PIDs)-1)
			for i, p := range m.killTreeInfo.PIDs[1:] {
				desc[i] = strconv.Itoa(p)
			}
			b.WriteString(fmt.Sprintf("Filhos: %s\n", strings.Join(desc, ", ")))
		}
		if m.killTreeInfo.Warning != "" {
			b.WriteString(m.theme.amber.Render("Aviso: "+m.killTreeInfo.Warning) + "\n")
		}
	}

	if e.ContainerAmbiguous {
		names := make([]string, 0, len(e.ContainerCandidates))
		for _, c := range e.ContainerCandidates {
			if c != nil {
				names = append(names, c.Name+" ("+c.ID+")")
			}
		}
		b.WriteString("\n" + m.theme.coral.Render("Atenção: associação de container ambígua ("+strings.Join(names, ", ")+") — ação automática bloqueada") + "\n")
	}

	if e.Process.IsSystem && e.Process.DangerWhy != "" {
		b.WriteString("\n" + m.theme.coral.Render("Atenção: processo de sistema ("+e.Process.DangerWhy+")") + "\n")
	}

	b.WriteString("\n")
	actions := []string{
		m.theme.keyCap.Render("enter/y") + " confirmar",
		m.theme.keyCap.Render("f") + " força",
	}
	if len(m.killOwners) > 1 {
		actions = append(actions, m.theme.keyCap.Render("tab")+" dono")
	}
	if e.Container != nil && !e.ContainerAmbiguous {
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
			b.WriteString(m.theme.aurora.Bold(i == 0).Render(fmt.Sprintf("%s%d  (http://localhost:%d)", prefix, p, p)))
			b.WriteByte('\n')
		}
	}
	b.WriteString("\n" + m.theme.muted.Render("c copiar primeira  ·  +/- faixa  ·  r atualizar  ·  esc fechar"))
	return m.theme.modalInfo.Width(54).Render(b.String())
}

func (m Model) renderHelpModal() string {
	rows := [][2]string{
		{"j / k / ↑ / ↓", "Navegar na lista"},
		{"tab / shift+tab / 1-8", "Alternar abas de filtro"},
		{"/", "Buscar por porta, PID, serviço, projeto ou dir"},
		{"u", "Ocultar / mostrar portas protegidas sem PID"},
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
	b.WriteString(m.theme.bright.Render("Atalhos do Havn"))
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
