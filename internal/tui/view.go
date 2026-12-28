package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

var userHomeDir = func() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

type tabHitRegion struct {
	startX int
	endX   int
	tabIdx int
}

func (m Model) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}

	if m.width == 0 || m.height == 0 {
		v := tea.NewView("Carregando PortHavn...")
		v.AltScreen = true
		v.ReportFocus = true
		v.MouseMode = tea.MouseModeCellMotion
		return v
	}

	var content string
	switch m.mode {
	case modeConfirmKill:
		content = m.placeOverlay(m.renderKillModal())
	case modeInspectModal:
		content = m.renderInspectModal()
	case modeFreePorts:
		content = m.placeOverlay(m.renderFreePortsModal())
	case modeDiff:
		content = m.renderDiffModal()
	case modeTheme:
		content = m.placeOverlay(m.renderThemeModal())
	case modeHelp:
		content = m.renderHelpModal()
	default:
		content = m.renderMain()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.ReportFocus = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m Model) placeOverlay(modal string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
}

func (m Model) renderMain() string {
	header := m.renderHeader()
	leftW, leftH, rightW, rightH := m.paneDimensions()
	left := m.renderLeftPane(leftW, leftH)
	right := m.renderRightPane(rightW, rightH)

	var body string
	if m.width < 90 {
		body = lipgloss.JoinVertical(lipgloss.Left, left, right)
	} else {
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}

	footer := m.renderFooter()
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) renderHeader() string {
	title := m.styles.brand.Render("PortHavn :: Portas")

	var statusStr string
	if m.paused {
		statusStr = m.styles.statusPaused.Render("○ pausado")
	} else if m.scanning || m.loading {
		statusStr = m.styles.statusSync.Render(m.spinner.View() + " atualizando")
	} else {
		statusStr = m.styles.statusLive.Render("● ao vivo")
	}

	portLabel := fmt.Sprintf("%d portas", len(m.all))
	if len(m.all) == 1 {
		portLabel = "1 porta"
	}
	sortDir := "↑"
	if m.sortDesc {
		sortDir = "↓"
	}

	parts := []string{title, statusStr, m.styles.muted.Render(portLabel)}
	parts = append(parts, m.styles.muted.Render(fmt.Sprintf("ordem: %s %s", strings.ToLower(m.sortMode.Label()), sortDir)))
	if m.hideSystem {
		parts = append(parts, m.styles.warn.Render("sem protegidas"))
	}
	if freePinned := m.freePinnedPorts(); len(freePinned) > 0 {
		strs := make([]string, len(freePinned))
		for i, p := range freePinned {
			strs[i] = strconv.Itoa(p)
		}
		parts = append(parts, m.styles.ok.Render("fixadas livres: "+strings.Join(strs, ",")))
	}

	boxW := max(24, m.width)
	innerW := max(20, boxW-4)
	joined := strings.Join(parts, "  ")
	return m.styles.headerBox.Width(boxW).Height(3).Render(clampSingleLine(joined, innerW))
}

func (m Model) countForTab(cat model.Category) int {
	n := 0
	for _, e := range m.all {
		if m.hideSystem && e.Process.Unknown && (cat == model.CatAll || cat == model.CatTCP || cat == model.CatUDP) {
			continue
		}
		switch cat {
		case model.CatAll:
			n++
		case model.CatDev:
			if e.Category == model.CatDev {
				n++
			}
		case model.CatDocker:
			if e.Container != nil || e.ContainerAmbiguous {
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

func (m Model) computeTabsRow(innerW int) (string, []tabHitRegion) {
	type renderedItem struct {
		tabIdx int
		text   string
		styled string
		width  int
	}

	buildItems := func(compact bool, count int) []renderedItem {
		out := make([]renderedItem, 0, count)
		for i := 0; i < count; i++ {
			t := defaultTabs[i]
			label := fmt.Sprintf("[%d] %s", i+1, t.label)
			if compact {
				label = fmt.Sprintf("[%d]%s", i+1, t.short)
			}
			active := m.styles.tabActive
			inactive := m.styles.tabInactive
			if compact {
				active = active.Padding(0, 0)
				inactive = inactive.Padding(0, 0)
			}
			var styled string
			if i == m.activeTab {
				styled = active.Render(label)
			} else {
				styled = inactive.Render(label)
			}
			out = append(out, renderedItem{
				tabIdx: i,
				text:   label,
				styled: styled,
				width:  lipgloss.Width(styled),
			})
		}
		return out
	}

	joinWidth := func(items []renderedItem, gap int) int {
		total := 0
		for i, it := range items {
			total += it.width
			if i > 0 {
				total += gap
			}
		}
		return total
	}

	renderItems := func(items []renderedItem, gap int, prefix, suffix string) (string, []tabHitRegion) {
		var b strings.Builder
		hits := make([]tabHitRegion, 0, len(items))
		x := 0
		if prefix != "" {
			b.WriteString(prefix)
			x += lipgloss.Width(prefix)
		}
		gapStr := strings.Repeat(" ", gap)
		for i, it := range items {
			if i > 0 {
				b.WriteString(gapStr)
				x += gap
			}
			hits = append(hits, tabHitRegion{startX: x, endX: x + it.width, tabIdx: it.tabIdx})
			b.WriteString(it.styled)
			x += it.width
		}
		if suffix != "" {
			b.WriteString(suffix)
		}
		return clampSingleLine(b.String(), innerW), hits
	}

	// Try full 8 tabs, then compact 8 tabs.
	for _, attempt := range []struct {
		compact bool
		gap     int
	}{
		{false, 1},
		{true, 1},
	} {
		items := buildItems(attempt.compact, len(defaultTabs))
		if joinWidth(items, attempt.gap) <= innerW {
			return renderItems(items, attempt.gap, "", "")
		}
	}

	// Window around activeTab while prioritizing the 4 primary tabs [1]..[4] when activeTab < 4.
	items := buildItems(false, len(defaultTabs))
	if joinWidth(items[:4], 1) > innerW {
		items = buildItems(true, len(defaultTabs))
	}
	lo, hi := m.activeTab, m.activeTab
	used := items[m.activeTab].width
	budget := max(items[m.activeTab].width, innerW-4)
	if m.activeTab < 4 {
		// Expand within primary 4 first so [1] Todas .. [4] Fixadas stay together.
		for {
			expanded := false
			if hi+1 < 4 && used+1+items[hi+1].width <= budget {
				hi++
				used += 1 + items[hi].width
				expanded = true
			}
			if lo-1 >= 0 && used+1+items[lo-1].width <= budget {
				lo--
				used += 1 + items[lo].width
				expanded = true
			}
			if !expanded {
				break
			}
		}
	}
	for {
		expanded := false
		if hi+1 < len(items) && used+1+items[hi+1].width <= budget {
			hi++
			used += 1 + items[hi].width
			expanded = true
		}
		if lo-1 >= 0 && used+1+items[lo-1].width <= budget {
			lo--
			used += 1 + items[lo].width
			expanded = true
		}
		if !expanded {
			break
		}
	}
	prefix := ""
	if lo > 0 {
		prefix = m.styles.muted.Render("‹ ")
	}
	suffix := ""
	if hi < len(items)-1 {
		suffix = m.styles.muted.Render(" ›")
	}
	return renderItems(items[lo:hi+1], 1, prefix, suffix)
}

func (m Model) renderLeftPane(w, h int) string {
	innerW := max(16, w-4)
	innerH := max(3, h-2)

	tabsRow, _ := m.computeTabsRow(innerW)
	headerLines := []string{
		tabsRow,
		m.styles.muted.Render(strings.Repeat("─", innerW)),
	}

	if m.mode == modeSearch {
		countStr := fmt.Sprintf(" %d/%d", len(m.visible), len(m.all))
		searchLine := m.styles.filterBadge.Render("/") + " " + m.searchInput.View() + m.styles.muted.Render(countStr)
		headerLines = append(headerLines, clampSingleLine(searchLine, innerW))
	} else if m.query != "" {
		countStr := fmt.Sprintf("%d/%d", len(m.visible), len(m.all))
		filterLine := m.styles.filterBadge.Render("FILTRO") + " " +
			m.styles.itemNormal.Render(truncateText(m.query, max(4, innerW-22))) + " " +
			m.styles.muted.Render(countStr+" (Esc)")
		headerLines = append(headerLines, clampSingleLine(filterLine, innerW))
	}

	listH := max(1, innerH-len(headerLines))
	body := m.renderPortTable(innerW, listH)

	content := strings.Join(append(headerLines, body), "\n")
	clamped := clampBoxContent(content, innerW, innerH)
	return m.styles.paneActive.Width(w).Height(h).Render(clamped)
}

func (m Model) renderPortTable(w, h int) string {
	showHint := h > 1
	availForTable := h
	if showHint {
		availForTable = h - 1
	}
	// Reserve 1 line for table column header.
	visibleRows := max(1, availForTable-1)

	portW := 5
	protoW := 4
	showKind := w >= 48
	showProc := w >= 66
	showScope := w >= 58
	showMem := w >= 84
	showUp := w >= 94

	kindW := 6
	procW := 12
	pidW := 6
	if showProc {
		pidW = 7
	}
	scopeW := 7
	memW := 5
	upW := 6

	// cursor (2) + port + sp + proto + sp + [kind+sp] + sp + [proc+sp] + pid + [sp+scope] + [sp+mem] + [sp+up]
	fixed := 2 + portW + 1 + protoW + 1 + pidW + 1
	if showKind {
		fixed += kindW + 1
	}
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
	whatW := max(8, w-fixed)

	var hdrParts []string
	hdrParts = append(hdrParts, fmt.Sprintf("  %*s", portW, "PORTA"))
	hdrParts = append(hdrParts, padRightWidth("PROT", protoW))
	if showKind {
		hdrParts = append(hdrParts, padRightWidth("TIPO", kindW))
	}
	hdrParts = append(hdrParts, padRightWidth("SERVIÇO", whatW))
	if showProc {
		hdrParts = append(hdrParts, padRightWidth("PROCESSO", procW))
	}
	hdrParts = append(hdrParts, fmt.Sprintf("%*s", pidW, "PID"))
	if showScope {
		hdrParts = append(hdrParts, padRightWidth("ALCANCE", scopeW))
	}
	if showMem {
		hdrParts = append(hdrParts, fmt.Sprintf("%*s", memW, "MEM"))
	}
	if showUp {
		hdrParts = append(hdrParts, fmt.Sprintf("%*s", upW, "UPTIME"))
	}

	lines := make([]string, 0, h)
	lines = append(lines, clampSingleLine(m.styles.tableHeader.Render(truncateText(strings.Join(hdrParts, " "), w)), w))

	if m.loading {
		lines = append(lines, clampSingleLine(m.styles.muted.Render(m.spinner.View()+" Escaneando portas locais..."), w))
	} else if len(m.visible) == 0 {
		msg := m.emptyTableMessage()
		emptyLines := strings.Split(wrapText(msg, w), "\n")
		for _, el := range emptyLines {
			if len(lines) >= availForTable {
				break
			}
			lines = append(lines, clampSingleLine(m.styles.emptyState.Render(el), w))
		}
	} else {
		end := min(len(m.visible), m.offset+visibleRows)
		for i := m.offset; i < end; i++ {
			e := m.visible[i]
			selected := i == m.cursor

			marker := m.rowCursorPrefix(e, selected)
			portStr := fmt.Sprintf("%*d", portW, e.Port)
			protoStr := padRightWidth(string(e.Protocol), protoW)
			kindLabel := e.CategoryLabel()
			kindStr := padRightWidth(kindLabel, kindW)
			whatStr := padRightWidth(truncateText(e.WhatLabel(), whatW), whatW)
			procLabel := e.Process.Name
			if procLabel == "" {
				procLabel = "protegido"
			}
			procStr := padRightWidth(truncateText(procLabel, procW), procW)
			pidLabel := "-"
			if e.Process.PID > 0 {
				pidLabel = strconv.Itoa(e.Process.PID)
				if len(e.ExtraPIDs) > 0 {
					pidLabel += fmt.Sprintf("+%d", len(e.ExtraPIDs))
				}
			}
			pidStr := fmt.Sprintf("%*s", pidW, truncateText(pidLabel, pidW))
			scopeLabel := e.Exposure()
			scopeStr := padRightWidth(scopeLabel, scopeW)
			memStr := fmt.Sprintf("%*s", memW, truncateText(model.FormatMemory(e.Process.MemoryKB), memW))
			up := e.Process.Uptime
			if up == "" {
				up = "-"
			}
			upStr := fmt.Sprintf("%*s", upW, truncateText(up, upW))

			if selected {
				parts := []string{marker + portStr, protoStr}
				if showKind {
					parts = append(parts, kindStr)
				}
				parts = append(parts, whatStr)
				if showProc {
					parts = append(parts, procStr)
				}
				parts = append(parts, pidStr)
				if showScope {
					parts = append(parts, scopeStr)
				}
				if showMem {
					parts = append(parts, memStr)
				}
				if showUp {
					parts = append(parts, upStr)
				}
				plain := truncateText(strings.Join(parts, " "), w)
				lines = append(lines, clampSingleLine(m.styles.itemSelected.Width(w).Render(plain), w))
				continue
			}

			var row strings.Builder
			row.WriteString(m.rowMarkerStyle(e).Render(marker))
			portStyle := m.styles.itemNormal
			if e.Pinned {
				portStyle = m.styles.badgePinned
			} else if e.IsNew {
				portStyle = m.styles.badgeNew
			} else if e.Process.Unknown {
				portStyle = m.styles.itemMuted
			}
			row.WriteString(portStyle.Render(portStr))
			row.WriteByte(' ')
			row.WriteString(m.styles.muted.Render(protoStr))
			if showKind {
				row.WriteByte(' ')
				row.WriteString(m.categoryStyle(kindLabel).Render(kindStr))
			}
			baseStyle := m.styles.itemNormal
			if e.IsNew {
				baseStyle = m.styles.itemNew
			} else if e.Process.Unknown {
				baseStyle = m.styles.itemMuted
			}
			row.WriteByte(' ')
			row.WriteString(baseStyle.Render(whatStr))
			if showProc {
				row.WriteByte(' ')
				row.WriteString(m.styles.muted.Render(procStr))
			}
			row.WriteByte(' ')
			row.WriteString(baseStyle.Render(pidStr))
			if showScope {
				row.WriteByte(' ')
				row.WriteString(m.exposureStyle(scopeLabel).Render(scopeStr))
			}
			if showMem {
				row.WriteByte(' ')
				row.WriteString(m.styles.muted.Render(memStr))
			}
			if showUp {
				row.WriteByte(' ')
				row.WriteString(m.styles.muted.Render(upStr))
			}
			lines = append(lines, clampSingleLine(row.String(), w))
		}
	}

	for len(lines) < availForTable {
		lines = append(lines, "")
	}

	if showHint {
		hint := m.contextualMiniHint()
		lines = append(lines, clampSingleLine(m.styles.muted.Render(truncateText(hint, w)), w))
	}

	return strings.Join(lines, "\n")
}

func (m Model) emptyTableMessage() string {
	switch {
	case m.lastErr != "":
		return "Falha ao escanear portas: " + m.lastErr
	case m.query != "":
		return fmt.Sprintf("Nenhuma porta corresponde a \"%s\". Pressione Esc para limpar a busca.", m.query)
	case defaultTabs[m.activeTab].cat == model.CatPinned:
		return "Nenhuma porta fixada ainda. Selecione uma porta em [1] Todas e pressione 'p' para fixar."
	case m.hideSystem:
		return "Nenhuma porta de usuário aberta. Pressione 'u' para exibir portas do sistema."
	default:
		return "Nenhuma porta encontrada nesta categoria. Pressione '1' para ver todas ou 'r' para atualizar."
	}
}

func (m Model) contextualMiniHint() string {
	e, ok := m.selectedEntry()
	if !ok {
		return "/:buscar  n:porta livre  r:atualizar  h:ajuda"
	}
	if e.Container != nil && !e.ContainerAmbiguous {
		return "x/k:parar container  p:fixar  Enter:detalhes  c:copiar"
	}
	if e.Process.Unknown || e.Process.PID <= 0 {
		return "protegida (use sudo)  p:fixar  Enter:detalhes  c:copiar"
	}
	return "x/k:liberar  p:fixar  Enter:detalhes  c:copiar"
}

func (m Model) rowCursorPrefix(e model.PortEntry, selected bool) string {
	if selected {
		return "> "
	}
	switch {
	case e.Pinned:
		return "★ "
	case e.IsNew:
		return "+ "
	case e.ContainerAmbiguous:
		return "! "
	case e.Container != nil:
		return "◆ "
	case e.Process.IsSystem || e.Process.Unknown:
		return "! "
	default:
		return "  "
	}
}

func (m Model) rowMarkerStyle(e model.PortEntry) lipgloss.Style {
	switch {
	case e.Pinned:
		return m.styles.badgePinned
	case e.IsNew:
		return m.styles.badgeNew
	case e.ContainerAmbiguous:
		return m.styles.warn
	case e.Container != nil:
		return m.styles.badgeDocker
	case e.Process.IsSystem || e.Process.Unknown:
		return m.styles.danger
	default:
		return m.styles.muted
	}
}

func (m Model) categoryStyle(kind string) lipgloss.Style {
	switch kind {
	case "dev":
		return m.styles.badgeDev
	case "docker":
		return m.styles.badgeDocker
	case "infra":
		return m.styles.badgeInfra
	default:
		return m.styles.muted
	}
}

func (m Model) exposureStyle(exp string) lipgloss.Style {
	switch exp {
	case "rede":
		return m.styles.warn
	default:
		return m.styles.muted
	}
}

func (m Model) renderRightPane(w, h int) string {
	innerW := max(16, w-4)
	innerH := max(3, h-2)

	var title string
	if e, ok := m.selectedEntry(); ok {
		title = fmt.Sprintf("Porta %d/%s", e.Port, strings.ToUpper(string(e.Protocol)))
		if e.Service != "" {
			title += " · " + e.Service
		}
	} else {
		title = "Inspetor de Porta"
	}

	pct := int(m.inspectorViewport.ScrollPercent() * 100)
	meta := m.styles.scrollTag.Render(fmt.Sprintf("%d%%", pct))
	hint := m.styles.muted.Render("J/K:rolar · Enter:tela cheia")
	if innerW < lipgloss.Width(title)+lipgloss.Width(meta)+lipgloss.Width(hint)+6 {
		hint = ""
	}
	rightMeta := meta
	if hint != "" {
		rightMeta = hint + "  " + meta
	}
	titleBudget := max(8, innerW-lipgloss.Width(rightMeta)-2)
	headerLine := clampSingleLine(
		m.styles.textBright.Render(truncateText(title, titleBudget))+"  "+rightMeta,
		innerW,
	)

	parts := []string{
		headerLine,
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		m.inspectorViewport.View(),
	}
	content := strings.Join(parts, "\n")
	clamped := clampBoxContent(content, innerW, innerH)
	return m.styles.paneInactive.Width(w).Height(h).Render(clamped)
}

func (m Model) formatDetails(e model.PortEntry, width int, includeActions bool) string {
	if width < 16 {
		width = 16
	}
	labelW := 10
	valW := max(width-labelW-1, 8)
	kv := func(label, val string) string {
		if val == "" {
			val = "-"
		}
		return m.styles.kvLabel.Render(padRightWidth(label, labelW)) + " " + m.styles.kvValue.Render(truncateText(val, valW))
	}

	var lines []string
	if e.Description != "" {
		lines = append(lines, m.styles.muted.Render(wrapText(e.Description, width)))
		lines = append(lines, "")
	}

	lines = append(lines, m.styles.sectionHeader.Render("Acesso"))
	scopeDesc := e.Address + " (" + e.Exposure() + ")"
	if e.IsWildcard() {
		scopeDesc = e.Address + " (exposta na rede)"
	}
	lines = append(lines, kv("Bind", scopeDesc))
	lines = append(lines, kv("URL", e.URL()))

	if e.Container != nil {
		runtime := e.Container.Runtime
		if runtime == "" {
			runtime = "docker"
		}
		lines = append(lines, "")
		lines = append(lines, m.styles.badgeDocker.Bold(true).Render("Container ("+runtime+")"))
		lines = append(lines, kv("Nome", e.Container.Name))
		if e.Container.ID != "" {
			lines = append(lines, kv("ID", e.Container.ID))
		}
		lines = append(lines, kv("Imagem", e.Container.Image))
		lines = append(lines, kv("Status", e.Container.Status))
		if e.Container.Project != "" {
			lines = append(lines, kv("Compose", e.Container.Project))
		}
	}

	if e.ContainerAmbiguous {
		lines = append(lines, "")
		lines = append(lines, m.styles.warn.Bold(true).Render("Container ambíguo"))
		lines = append(lines, m.styles.muted.Render(wrapText("Múltiplos containers coincidem com este socket; ação automática bloqueada.", width)))
		for _, c := range e.ContainerCandidates {
			if c != nil {
				lines = append(lines, m.styles.muted.Render(truncateText("  - "+c.Name+" ("+c.ID+")", width)))
			}
		}
	}

	if e.ProjectHint != "" || e.Process.CWD != "" {
		lines = append(lines, "")
		lines = append(lines, m.styles.sectionHeader.Render("Origem"))
		if e.ProjectHint != "" {
			lines = append(lines, kv("Projeto", e.ProjectHint))
		}
		if e.Process.CWD != "" {
			lines = append(lines, m.styles.muted.Render(wrapText(shortenHome(e.Process.CWD), width)))
		}
	}

	lines = append(lines, "")
	lines = append(lines, m.styles.sectionHeader.Render("Processo"))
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
			children := make([]string, len(e.Process.Children))
			for i, c := range e.Process.Children {
				children[i] = strconv.Itoa(c)
			}
			lines = append(lines, kv("Filhos", fmt.Sprintf("%d (%s)", len(e.Process.Children), strings.Join(children, ", "))))
		}
		lines = append(lines, kv("Usuário", e.Process.User))
		lines = append(lines, kv("Memória", model.FormatMemory(e.Process.MemoryKB)))
		lines = append(lines, kv("Uptime", e.Process.Uptime))
		if e.Process.Exe != "" {
			lines = append(lines, kv("Binário", shortenHome(e.Process.Exe)))
		}
	} else {
		lines = append(lines, m.styles.warn.Render("PID protegido pelo sistema."))
		lines = append(lines, m.styles.muted.Render("Rode: sudo porthavn"))
	}

	if e.Process.Cmdline != "" {
		lines = append(lines, "")
		lines = append(lines, m.styles.sectionHeader.Render("Comando"))
		lines = append(lines, m.styles.text.Render(wrapText(e.Process.Cmdline, width)))
	}

	lines = append(lines, "")
	lines = append(lines, m.styles.sectionHeader.Render("Proteção"))
	switch {
	case e.ContainerAmbiguous:
		lines = append(lines, m.styles.warn.Render("Associação ambígua — parada automática bloqueada"))
	case e.Process.IsSystem && e.Process.DangerWhy != "":
		lines = append(lines, m.styles.danger.Render(wrapText("Processo de sistema: "+e.Process.DangerWhy, width)))
	case e.Process.Unknown || e.Process.PID <= 0:
		lines = append(lines, m.styles.warn.Render("Sem permissão de leitura (use sudo)"))
	case e.Process.DangerWhy != "":
		lines = append(lines, m.styles.warn.Render(wrapText(e.Process.DangerWhy, width)))
	default:
		lines = append(lines, m.styles.ok.Render("Processo de usuário — seguro para liberar"))
	}

	if includeActions {
		lines = append(lines, "")
		lines = append(lines, m.styles.sectionHeader.Render("Ações Diretas"))
		pinLabel := "Fixar porta"
		if e.Pinned {
			pinLabel = "Remover das fixadas"
		}
		killLabel := "Liberar (SIGTERM)"
		forceLabel := "Forçar (SIGKILL)"
		if e.Container != nil && !e.ContainerAmbiguous {
			killLabel = "Parar container (docker stop)"
			forceLabel = "Forçar container (docker kill)"
		}
		lines = append(lines, m.styles.keyCap.Render("x/k")+" "+m.styles.muted.Render(killLabel))
		lines = append(lines, m.styles.keyCap.Render("X")+"   "+m.styles.muted.Render(forceLabel))
		lines = append(lines, m.styles.keyCap.Render("p")+"   "+m.styles.muted.Render(pinLabel))
		lines = append(lines, m.styles.keyCap.Render("c")+"   "+m.styles.muted.Render("Copiar URL"))
		lines = append(lines, m.styles.keyCap.Render("C/Y")+" "+m.styles.muted.Render("Copiar comando / PID"))
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderFooter() string {
	maxW := max(20, m.width)

	var top string
	if m.toast != "" {
		switch m.toastLevel {
		case toastError:
			top = m.styles.bannerError.Render(truncateText(m.toast, maxW))
		case toastWarning:
			top = m.styles.bannerWarn.Render(truncateText(m.toast, maxW))
		default:
			top = m.styles.bannerInfo.Render(truncateText(m.toast, maxW))
		}
	} else if m.lastErr != "" {
		top = m.styles.bannerError.Render(truncateText("Erro: "+m.lastErr, maxW))
	} else {
		top = m.styles.footer.Render(truncateText("x/k:liberar p:fixar d:diff s:ordenar T:temas h:help q:sair", maxW))
	}

	cmdStr := m.lastCmd
	if cmdStr == "" {
		cmdStr = "ss -H -tulpn"
	}
	avail := max(8, maxW-17)
	bottom := m.styles.cmdBadge.Render("CMD") + " " + m.styles.cmdText.Render("Executado: "+truncateText(cmdStr, avail))

	return clampSingleLine(top, maxW) + "\n" + clampSingleLine(bottom, maxW)
}

func (m Model) modalWidth(preferred int) int {
	maxOuter := max(m.width-4, 24)
	outer := min(preferred, maxOuter)
	return max(outer-2, 20)
}

func (m Model) renderKillModal() string {
	plan := m.currentKillPlan()
	e := plan.Entry
	cmdPreview := killPlanCommand(plan)

	modeText := plan.Action
	if plan.UseDocker && e.Container != nil {
		modeText = fmt.Sprintf("%s %s (%s)", plan.Action, e.Container.Name, e.Container.ID)
	} else if plan.Action == "SIGTERM" {
		modeText = "SIGTERM (gracioso)"
	} else if plan.Action == "SIGKILL" {
		modeText = "SIGKILL (forçado)"
	}
	if !plan.UseDocker && plan.Tree && plan.Action != "blocked" {
		modeText += " + filhos"
	}

	contentW := max(16, m.modalWidth(68)-4)
	var b strings.Builder
	b.WriteString(m.styles.danger.Bold(true).Render(truncateText(fmt.Sprintf("Prévia: liberar porta %d/%s?", plan.Port, strings.ToUpper(string(plan.Protocol))), contentW)))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("Alvo:   %s\n", m.styles.textBright.Render(truncateText(plan.DisplayName, max(contentW-8, 12)))))
	if len(m.killOwners) > 1 {
		b.WriteString(fmt.Sprintf("Dono:   %d/%d (tab alterna entre %d donos)\n",
			m.killOwnerIdx+1, len(m.killOwners), len(m.killOwners)))
	}
	if e.Description != "" {
		b.WriteString(fmt.Sprintf("Info:   %s\n", m.styles.muted.Render(truncateText(e.Description, max(contentW-8, 12)))))
	}
	if plan.PID > 0 {
		b.WriteString(fmt.Sprintf("PID:    %d\n", plan.PID))
	}
	if e.Process.CWD != "" {
		b.WriteString(fmt.Sprintf("Dir:    %s\n", truncateText(shortenHome(e.Process.CWD), max(contentW-8, 12))))
	}
	b.WriteString(fmt.Sprintf("Ação:   %s\n", m.styles.warn.Render(truncateText(modeText, max(contentW-8, 12)))))
	if cmdPreview != "" {
		b.WriteString(fmt.Sprintf("CMD:    %s\n", m.styles.info.Render(truncateText(cmdPreview, max(contentW-8, 12)))))
	}

	if !plan.UseDocker && plan.Tree {
		if len(plan.Descendants) > 0 {
			desc := make([]string, len(plan.Descendants))
			for i, p := range plan.Descendants {
				desc[i] = strconv.Itoa(p)
			}
			b.WriteString(wrapText("Filhos: "+strings.Join(desc, ", "), contentW) + "\n")
		}
		if plan.Warning != "" {
			b.WriteString(m.styles.warn.Render(wrapText("Aviso: "+plan.Warning, contentW)) + "\n")
		}
	}

	if plan.ContainerAmbiguous {
		b.WriteString("\n" + m.styles.danger.Render(wrapText("Atenção: "+plan.BlockedReason+" — ação automática bloqueada", contentW)) + "\n")
	} else if plan.BlockedReason != "" {
		b.WriteString("\n" + m.styles.danger.Render(wrapText("Bloqueio: "+plan.BlockedReason, contentW)) + "\n")
	}

	if e.Process.IsSystem && e.Process.DangerWhy != "" {
		b.WriteString("\n" + m.styles.danger.Render(wrapText("Atenção: processo de sistema ("+e.Process.DangerWhy+")", contentW)) + "\n")
	}

	b.WriteString("\n")
	var actions []string
	if plan.Action == "blocked" {
		if len(m.killOwners) > 1 {
			actions = append(actions, m.styles.keyCap.Render("tab")+" dono")
		}
		actions = append(actions, m.styles.keyCap.Render("esc")+" fechar")
	} else {
		actions = append(actions,
			m.styles.keyCap.Render("enter/s/y")+" confirmar",
			m.styles.keyCap.Render("f")+" força",
		)
		if len(m.killOwners) > 1 {
			actions = append(actions, m.styles.keyCap.Render("tab")+" dono")
		}
		if e.Container != nil && !e.ContainerAmbiguous {
			actions = append(actions, m.styles.keyCap.Render("d")+" docker")
		} else {
			actions = append(actions, m.styles.keyCap.Render("t")+" árvore")
		}
		actions = append(actions, m.styles.keyCap.Render("esc")+" cancelar")
	}
	b.WriteString(m.styles.muted.Render(wrapText(strings.Join(actions, "  "), contentW)))

	return m.styles.modalDangerBox.Width(m.modalWidth(68)).Render(b.String())
}

func (m Model) renderInspectModal() string {
	modalW := max(40, min(m.width-4, 92))
	modalH := max(10, min(m.height-2, 34))
	innerW := max(24, modalW-4)
	innerH := max(4, modalH-2)

	title := "Inspetor de Porta"
	if e, ok := m.selectedEntry(); ok {
		title = fmt.Sprintf("Porta %d/%s", e.Port, strings.ToUpper(string(e.Protocol)))
		if e.Service != "" {
			title += " · " + e.Service
		}
	}
	pct := int(m.inspectModalVP.ScrollPercent() * 100)
	statusTag := fmt.Sprintf("%d%%", pct)
	headerLine := clampSingleLine(
		m.styles.modalTitle.Render(truncateText(title, max(12, innerW-lipgloss.Width(statusTag)-2)))+"  "+m.styles.scrollTag.Render(statusTag),
		innerW,
	)

	controls := "j/k/mouse:rolar  x:parar  X:forçar  p:fixar  c:URL  C:cmd  Y:PID  Esc/q:fechar"
	parts := []string{
		headerLine,
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		m.inspectModalVP.View(),
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		clampSingleLine(m.styles.muted.Render(truncateText(controls, innerW)), innerW),
	}

	clamped := clampBoxContent(strings.Join(parts, "\n"), innerW, innerH)
	box := m.styles.paneActive.Width(modalW).Height(modalH).Render(clamped)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderFreePortsModal() string {
	w := m.modalWidth(60)
	contentW := max(16, w-4)
	pinned := m.cfg.PinnedSet()
	var b strings.Builder
	b.WriteString(m.styles.modalTitle.Render(truncateText(fmt.Sprintf("Próximas portas livres (a partir de %d)", m.freeStart), contentW)))
	b.WriteString("\n\n")
	switch {
	case m.freeLoading:
		b.WriteString(m.styles.muted.Render(m.spinner.View() + " Buscando..."))
	case len(m.freeList) == 0:
		b.WriteString(m.styles.emptyState.Render("Nenhuma porta livre encontrada nesta faixa."))
	default:
		for i, p := range m.freeList {
			selected := i == m.freeCursor
			prefix := "  "
			if selected {
				prefix = "> "
			}
			pinMark := ""
			if pinned[p] {
				pinMark = " ★"
			}
			line := fmt.Sprintf("%s%d%s  http://localhost:%d", prefix, p, pinMark, p)
			line = truncateText(line, contentW)
			if selected {
				b.WriteString(m.styles.modalOptionSel.Width(contentW).Render(line))
			} else {
				b.WriteString(m.styles.text.Render(line))
			}
			b.WriteByte('\n')
		}
	}
	b.WriteString("\n" + m.styles.muted.Render(truncateText("enter/c:copiar  p:fixar  +/-:±100  [/]:±1000  r:atualizar  Esc:fechar", contentW)))
	return m.styles.modalBox.Width(w).Render(b.String())
}

func (m Model) renderDiffBody(width int) string {
	var body []string
	switch {
	case m.diffErr != "":
		body = append(body, m.styles.danger.Render(wrapText("Erro ao ler referência: "+m.diffErr, width)))
		body = append(body, "")
		body = append(body, m.styles.muted.Render("Pressione 's' para sobrescrever com o estado atual."))
	case m.diffBaseline == nil:
		body = append(body, m.styles.emptyState.Render("Nenhuma referência salva para este projeto."))
		body = append(body, m.styles.muted.Render("Pressione 's' para salvar o estado atual como referência."))
	case m.diffResult == nil || !m.diffResult.HasChanges:
		unchanged := 0
		if m.diffResult != nil {
			unchanged = m.diffResult.Unchanged
		}
		body = append(body, m.styles.muted.Render(fmt.Sprintf("Base salva em %s (%d portas)", m.diffBaseline.SavedAt.Format("02/01 15:04:05"), len(m.diffBaseline.Entries))))
		body = append(body, "")
		body = append(body, m.styles.ok.Render(fmt.Sprintf("Nenhuma alteração detectada (%d inalterada(s)).", unchanged)))
	default:
		diff := m.diffResult
		body = append(body, m.styles.muted.Render(fmt.Sprintf("Base salva em %s", m.diffBaseline.SavedAt.Format("02/01 15:04:05"))))
		if len(diff.ExposureChanges) > 0 {
			body = append(body, "")
			body = append(body, m.styles.sectionHeader.Render("Exposição alterada"))
			for _, ch := range diff.ExposureChanges {
				label := diffEntryLabel(ch.ContainerName, ch.Service, ch.ProcessName)
				line := fmt.Sprintf("~ %d/%s  %s -> %s  %s", ch.Port, ch.Protocol, ch.BeforeExposure, ch.AfterExposure, label)
				style := m.styles.text
				if ch.LocalToAll {
					line += " (local -> rede)"
					style = m.styles.danger
				} else if ch.Escalated {
					line += " (ampliada)"
					style = m.styles.warn
				}
				body = append(body, style.Render(truncateText(line, width)))
			}
		}
		if len(diff.Added) > 0 {
			body = append(body, "")
			body = append(body, m.styles.sectionHeader.Render("Novas"))
			for _, e := range diff.Added {
				label := diffEntryLabel(e.ContainerName, e.Service, e.ProcessName)
				line := fmt.Sprintf("+ %d/%s  [%s]  %s", e.Port, e.Protocol, e.Exposure, label)
				body = append(body, m.styles.ok.Render(truncateText(line, width)))
			}
		}
		if len(diff.Removed) > 0 {
			body = append(body, "")
			body = append(body, m.styles.sectionHeader.Render("Ausentes"))
			for _, e := range diff.Removed {
				label := diffEntryLabel(e.ContainerName, e.Service, e.ProcessName)
				line := fmt.Sprintf("- %d/%s  [%s]  %s", e.Port, e.Protocol, e.Exposure, label)
				body = append(body, m.styles.muted.Render(truncateText(line, width)))
			}
		}
		body = append(body, "")
		body = append(body, m.styles.muted.Render(fmt.Sprintf("Inalteradas: %d", diff.Unchanged)))
	}
	return strings.Join(body, "\n")
}

func (m Model) renderDiffModal() string {
	modalW := max(40, min(m.width-4, 92))
	modalH := max(10, min(m.height-2, 32))
	innerW := max(24, modalW-4)
	innerH := max(4, modalH-2)

	title := "Comparação de portas"
	if m.diffProject != "" {
		title += " · " + m.diffProject
	}
	pct := int(m.diffViewport.ScrollPercent() * 100)
	statusTag := fmt.Sprintf("%d%%", pct)
	headerLine := clampSingleLine(
		m.styles.modalTitle.Render(truncateText(title, max(12, innerW-lipgloss.Width(statusTag)-2)))+"  "+m.styles.scrollTag.Render(statusTag),
		innerW,
	)

	controls := "s:salvar referência  j/k/mouse:rolar  Esc/q:fechar"
	if m.diffBaseline != nil {
		controls = "s:atualizar ref  d:remover ref  j/k/mouse:rolar  Esc/q:fechar"
	}
	parts := []string{
		headerLine,
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		m.diffViewport.View(),
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		clampSingleLine(m.styles.muted.Render(truncateText(controls, innerW)), innerW),
	}
	clamped := clampBoxContent(strings.Join(parts, "\n"), innerW, innerH)
	box := m.styles.paneActive.Width(modalW).Height(modalH).Render(clamped)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) renderThemeModal() string {
	themes := availableThemes()
	maxVis := max(4, min(len(themes), max(4, m.height-10)))
	start, end := visibleWindow(m.themeIdx, len(themes), maxVis)
	maxRowW := max(20, m.modalWidth(82)-6)
	var rows []string
	for i := start; i < end; i++ {
		th := themes[i]
		marker := "  "
		if i == m.themeIdx {
			marker = "▶ "
		}
		swatches := lipgloss.NewStyle().Foreground(th.Accent).Render("●") +
			lipgloss.NewStyle().Foreground(th.Success).Render("●") +
			lipgloss.NewStyle().Foreground(th.Info).Render("●")
		label := truncateText(fmt.Sprintf("%s%-16s  %s", marker, th.Name, th.Description), max(12, maxRowW-4))
		if i == m.themeIdx {
			rows = append(rows, swatches+" "+m.styles.modalOptionSel.Render(label))
		} else {
			rows = append(rows, swatches+" "+m.styles.modalOption.Render(label))
		}
	}
	title := fmt.Sprintf("Escolher Tema (%d/%d) — pré-visualização ao vivo", m.themeIdx+1, len(themes))
	body := m.styles.modalTitle.Render(truncateText(title, maxRowW)) + "\n\n" +
		strings.Join(rows, "\n") + "\n\n" +
		m.styles.muted.Render(truncateText("j/k/mouse: navegar   Enter: salvar   Esc: cancelar", maxRowW))
	return m.styles.modalBox.MaxWidth(max(40, m.width-6)).Render(body)
}

type helpEntry struct {
	key  string
	desc string
}

func (m Model) renderHelpSection(title string, entries []helpEntry, colW int) string {
	const keyColW = 13
	lines := []string{
		clampSingleLine(m.styles.sectionHeader.Render(title), colW),
		m.styles.muted.Render(strings.Repeat("─", max(8, colW))),
	}
	descW := max(10, colW-keyColW-1)
	for _, e := range entries {
		kPadded := padRightWidth(truncateText(e.key, keyColW), keyColW)
		dText := truncateText(e.desc, descW)
		row := m.styles.keyCap.Render(kPadded) + " " + m.styles.itemNormal.Render(dText)
		lines = append(lines, clampSingleLine(row, colW))
	}
	return strings.Join(lines, "\n")
}

func (m Model) renderHelpGuideContent(width int) string {
	geral := []helpEntry{
		{"1-8 / Tab", "Trocar aba de filtro"},
		{"↑ / ↓ / j", "Navegar na tabela"},
		{"g / G", "Ir para início / fim"},
		{"PgUp / PgDn", "Avançar / voltar página"},
		{"K / J", "Rolar inspetor (direita)"},
		{"/", "Buscar porta/PID/serviço"},
		{"T", "Escolher tema (13 temas)"},
		{"Espaço / P", "Pausar / retomar ao vivo"},
		{"r / R / F5", "Atualizar imediatamente"},
		{"h / ?", "Abrir / fechar ajuda"},
		{"q / Ctrl+C", "Sair do PortHavn"},
	}
	acoes := []helpEntry{
		{"x / k / Del", "Liberar (SIGTERM/docker)"},
		{"X", "Forçar (SIGKILL/kill)"},
		{"p / f", "Fixar / desafixar porta"},
		{"c / y", "Copiar URL"},
		{"C", "Copiar comando"},
		{"Y", "Copiar PID"},
		{"u", "Ocultar / ver sistema"},
		{"s / S", "Trocar / inverter ordem"},
	}
	inspecao := []helpEntry{
		{"Enter / i", "Inspetor em tela cheia"},
		{"d / b", "Comparar diff (baseline)"},
		{"n", "Próximas portas livres"},
		{"Esc", "Limpar busca / fechar"},
	}
	filtros := []helpEntry{
		{"[1] Todas", "Todas as portas abertas"},
		{"[2] Dev", "Servidores de dev"},
		{"[3] Docker", "Containers Docker/Podman"},
		{"[4] Fixadas", "Portas na sua watchlist"},
		{"[5-8]", "Infra / TCP / UDP / Sys"},
		{"Mouse", "Clicar aba/linha e rolar"},
	}

	if width >= 82 {
		colW := (width - 4) / 2
		gap := "    "
		row1 := lipgloss.JoinHorizontal(
			lipgloss.Top,
			lipgloss.NewStyle().Width(colW).Render(m.renderHelpSection("Geral & Navegação", geral, colW)),
			gap,
			lipgloss.NewStyle().Width(colW).Render(m.renderHelpSection("Portas & Ações", acoes, colW)),
		)
		row2 := lipgloss.JoinHorizontal(
			lipgloss.Top,
			lipgloss.NewStyle().Width(colW).Render(m.renderHelpSection("Inspeção & Comparação", inspecao, colW)),
			gap,
			lipgloss.NewStyle().Width(colW).Render(m.renderHelpSection("Filtros & Mouse", filtros, colW)),
		)
		return strings.Join([]string{row1, "", row2}, "\n")
	}

	return strings.Join([]string{
		m.renderHelpSection("Geral & Navegação", geral, width),
		"",
		m.renderHelpSection("Portas & Ações", acoes, width),
		"",
		m.renderHelpSection("Inspeção & Comparação", inspecao, width),
		"",
		m.renderHelpSection("Filtros & Mouse", filtros, width),
	}, "\n")
}

func (m Model) renderHelpModal() string {
	modalW := max(40, min(m.width-4, 100))
	modalH := max(10, min(m.height-2, 34))
	innerW := max(24, modalW-4)
	innerH := max(4, modalH-2)

	pct := int(m.helpViewport.ScrollPercent() * 100)
	statusTag := fmt.Sprintf("%d%%", pct)
	headerLine := clampSingleLine(
		m.styles.modalTitle.Render(truncateText("Guia de Atalhos do PortHavn", max(12, innerW-lipgloss.Width(statusTag)-2)))+"  "+m.styles.scrollTag.Render(statusTag),
		innerW,
	)

	parts := []string{
		headerLine,
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		m.helpViewport.View(),
		m.styles.muted.Render(strings.Repeat("─", innerW)),
		clampSingleLine(m.styles.muted.Render(truncateText("j/k ou mouse: rolar   Esc / h / ? / Enter: fechar", innerW)), innerW),
	}

	clamped := clampBoxContent(strings.Join(parts, "\n"), innerW, innerH)
	box := m.styles.paneActive.Width(modalW).Height(modalH).Render(clamped)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func diffEntryLabel(container, service, proc string) string {
	if container != "" {
		if service != "" {
			return container + " · " + service
		}
		return container
	}
	if service != "" {
		return service
	}
	if proc != "" {
		return proc
	}
	return "-"
}

func visibleWindow(cursor, total, height int) (int, int) {
	if total <= height {
		return 0, total
	}
	start := cursor - height/2
	if start < 0 {
		start = 0
	}
	end := start + height
	if end > total {
		end = total
		start = end - height
	}
	return start, end
}

func shortenHome(p string) string {
	home := userHomeDir()
	if home == "" || home == "/" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+"/") {
		return "~" + p[len(home):]
	}
	return p
}

func clampBoxContent(content string, maxW, maxH int) string {
	if maxW <= 0 || maxH <= 0 {
		return ""
	}
	return lipgloss.NewStyle().MaxWidth(maxW).MaxHeight(maxH).Render(content)
}

func clampSingleLine(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	return lipgloss.NewStyle().MaxWidth(maxW).MaxHeight(1).Render(s)
}

func padRightWidth(s string, w int) string {
	sw := lipgloss.Width(s)
	if sw >= w {
		return s
	}
	return s + strings.Repeat(" ", w-sw)
}

func truncateText(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	if lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	target := maxW - 1
	var out strings.Builder
	curW := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if curW+rw > target {
			break
		}
		out.WriteRune(r)
		curW += rw
	}
	out.WriteRune('…')
	return out.String()
}

// wrapText performs word-aware wrapping to width display columns.
func wrapText(s string, width int) string {
	if width <= 4 || lipgloss.Width(s) <= width {
		return s
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return ""
	}
	var lines []string
	cur := ""
	curW := 0
	for _, word := range words {
		ww := lipgloss.Width(word)
		if ww > width {
			if cur != "" {
				lines = append(lines, cur)
				cur = ""
				curW = 0
			}
			rem := word
			for lipgloss.Width(rem) > width {
				chunk := ""
				cw := 0
				consumed := 0
				for idx, r := range rem {
					rw := lipgloss.Width(string(r))
					if cw+rw > width && cw > 0 {
						break
					}
					chunk += string(r)
					cw += rw
					consumed = idx + len(string(r))
				}
				lines = append(lines, chunk)
				rem = rem[consumed:]
			}
			cur = rem
			curW = lipgloss.Width(rem)
			continue
		}
		if cur == "" {
			cur = word
			curW = ww
			continue
		}
		if curW+1+ww <= width {
			cur += " " + word
			curW += 1 + ww
		} else {
			lines = append(lines, cur)
			cur = word
			curW = ww
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}
