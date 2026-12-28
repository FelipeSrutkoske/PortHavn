package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/FelipeSrutkoske/PortHavn/internal/model"
)

const wideLayoutMinWidth = 110

var userHomeDir = func() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Carregando porthavn..."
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
		line := " " + m.theme.muted.Render("fixadas livres: ") + m.theme.ok.Render(strings.Join(strs, "  "))
		sections = append(sections, truncateANSI(line, m.width))
	}

	sideBySide := m.width >= wideLayoutMinWidth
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
	case modeDiff:
		return m.placeOverlay(m.renderDiffModal())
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
	left := " " + m.theme.brand.Render("porthavn")

	statusText := "● ao vivo"
	statusStyle := m.theme.liveDot
	if m.paused {
		statusText = "○ pausado"
		statusStyle = m.theme.pausedDot
	} else if m.scanning && !m.loading {
		statusText = "◌ atualizando"
		statusStyle = m.theme.syncDot
	}

	sortDir := "↑"
	if m.sortDesc {
		sortDir = "↓"
	}
	portLabel := fmt.Sprintf("%d portas", len(m.all))
	if len(m.all) == 1 {
		portLabel = "1 porta"
	}

	// Lowest priority first so narrow terminals gracefully shed metadata without wrapping.
	pieces := []string{
		m.theme.muted.Render(fmt.Sprintf("ordem: %s %s", strings.ToLower(m.sortMode.Label()), sortDir)),
	}
	if m.hideSystem {
		pieces = append(pieces, m.theme.warn.Render("sem protegidas"))
	}
	pieces = append(pieces,
		m.theme.muted.Render(portLabel),
		statusStyle.Render(statusText),
	)

	sep := "   "
	avail := m.width - lipgloss.Width(left) - 3
	if avail < 0 {
		avail = 0
	}
	var right string
	for len(pieces) > 0 {
		cand := strings.Join(pieces, sep)
		if lipgloss.Width(cand) <= avail {
			right = cand
			break
		}
		pieces = pieces[1:]
	}
	if right == "" && avail > 0 {
		right = truncateANSI(statusStyle.Render(statusText), avail)
	}

	var titleRow string
	if right == "" {
		titleRow = truncateANSI(left, m.width)
	} else {
		gap := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 1
		if gap < 1 {
			gap = 1
		}
		titleRow = truncateANSI(left+strings.Repeat(" ", gap)+right, m.width)
	}

	rule := m.theme.headerRule.Render(strings.Repeat("─", maxInt(m.width, 1)))
	return titleRow + "\n" + rule
}

func (m Model) renderTabs() string {
	type renderedTab struct {
		plainW int
		styled string
	}
	items := make([]renderedTab, len(defaultTabs))
	for i, t := range defaultTabs {
		count := strconv.Itoa(m.countForTab(t.cat))
		var styled string
		if i == m.activeTab {
			styled = m.theme.tabActive.Render(t.label) + " " + m.theme.dim.Render(count)
		} else {
			styled = m.theme.tabInactive.Render(t.label) + " " + m.theme.dim.Render(count)
		}
		items[i] = renderedTab{
			plainW: lipgloss.Width(t.label) + 1 + len(count),
			styled: styled,
		}
	}

	maxW := m.width - 2
	if maxW < 4 {
		return truncateANSI(" "+items[m.activeTab].styled, m.width)
	}

	for _, gapStr := range []string{"   ", " "} {
		gapW := len(gapStr)
		total := 0
		parts := make([]string, len(items))
		for i, it := range items {
			total += it.plainW
			if i > 0 {
				total += gapW
			}
			parts[i] = it.styled
		}
		if total <= maxW {
			return " " + strings.Join(parts, gapStr)
		}
	}

	// Window around activeTab so the tab bar strictly remains a single line.
	lo, hi := m.activeTab, m.activeTab
	used := items[m.activeTab].plainW
	budget := maxW - 4 // reserve room for "‹ " and " ›"
	if budget < items[m.activeTab].plainW {
		return truncateANSI(" "+items[m.activeTab].styled, m.width)
	}
	for {
		expanded := false
		if hi+1 < len(items) && used+1+items[hi+1].plainW <= budget {
			hi++
			used += 1 + items[hi].plainW
			expanded = true
		}
		if lo-1 >= 0 && used+1+items[lo-1].plainW <= budget {
			lo--
			used += 1 + items[lo].plainW
			expanded = true
		}
		if !expanded {
			break
		}
	}

	parts := make([]string, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		parts = append(parts, items[i].styled)
	}
	prefix := " "
	if lo > 0 {
		prefix = m.theme.dim.Render("‹") + " "
	}
	suffix := ""
	if hi < len(items)-1 {
		suffix = " " + m.theme.dim.Render("›")
	}
	return truncateANSI(prefix+strings.Join(parts, " ")+suffix, m.width)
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

func (m Model) renderSearchBar() string {
	cursor := ""
	if m.mode == modeSearch {
		cursor = m.theme.dev.Render("▌")
	}
	matchCount := fmt.Sprintf("%d/%d", len(m.visible), len(m.all))
	hint := m.theme.muted.Render("   esc limpar")
	if m.mode == modeSearch {
		hint = m.theme.muted.Render("   enter aplicar  ctrl+u limpar  esc cancelar")
	}
	line := " " + m.theme.searchPrompt.Render("/") + " " + m.theme.searchBox.Render(m.query) + cursor + "  " + m.theme.dim.Render(matchCount) + hint
	return truncateANSI(line, m.width)
}

func renderTitledBox(width, innerH int, titleLeft, titleRight string, bodyLines []string, borderStyle, titleStyle, metaStyle lipgloss.Style) string {
	if width < 8 {
		width = 8
	}
	if innerH < 1 {
		innerH = 1
	}
	innerW := width - 2
	contentW := innerW - 2
	if contentW < 1 {
		contentW = 1
	}

	// Build top border: ┌─ titleLeft ─── titleRight ─┐
	leftPlain := truncateText(titleLeft, maxInt(1, innerW-4))
	rightPlain := titleRight
	leftSeg := ""
	leftW := 0
	if leftPlain != "" {
		leftSeg = " " + leftPlain + " "
		leftW = lipgloss.Width(leftSeg)
	}
	rightSeg := ""
	rightW := 0
	if rightPlain != "" && leftW+lipgloss.Width(rightPlain)+4 <= innerW {
		rightSeg = " " + rightPlain + " "
		rightW = lipgloss.Width(rightSeg)
	}

	lead := 1
	trail := 1
	fill := innerW - lead - leftW - rightW - trail
	if fill < 0 {
		trail = 0
		fill = innerW - lead - leftW - rightW
		if fill < 0 {
			fill = 0
		}
	}
	top := borderStyle.Render("┌"+strings.Repeat("─", lead)) +
		titleStyle.Render(leftSeg) +
		borderStyle.Render(strings.Repeat("─", fill)) +
		metaStyle.Render(rightSeg) +
		borderStyle.Render(strings.Repeat("─", trail)+"┐")

	leftBar := borderStyle.Render("│")
	rightBar := borderStyle.Render("│")

	var out strings.Builder
	out.WriteString(top)
	for i := 0; i < innerH; i++ {
		out.WriteByte('\n')
		line := ""
		if i < len(bodyLines) {
			line = bodyLines[i]
		}
		line = truncateANSI(line, contentW)
		pad := contentW - lipgloss.Width(line)
		if pad < 0 {
			pad = 0
		}
		out.WriteString(leftBar)
		out.WriteByte(' ')
		out.WriteString(line)
		if pad > 0 {
			out.WriteString(strings.Repeat(" ", pad))
		}
		out.WriteByte(' ')
		out.WriteString(rightBar)
	}

	out.WriteByte('\n')
	out.WriteString(borderStyle.Render("└" + strings.Repeat("─", innerW) + "┘"))
	return out.String()
}

func (m Model) renderTable(totalWidth int) string {
	innerW := totalWidth - 4
	if innerW < 20 {
		innerW = 20
	}
	th := m.tableHeight()
	innerH := th + 1

	titleRight := ""
	if !m.loading && len(m.visible) > 0 {
		titleRight = fmt.Sprintf("%d/%d", m.cursor+1, len(m.visible))
	}

	markerW := 1
	portW := 5
	protoW := 4
	showKind := innerW >= 58
	showScope := innerW >= 66
	showProc := innerW >= 78
	showMem := innerW >= 88
	showUp := innerW >= 96

	kindW := 6
	procW := 13
	pidW := 7
	if showProc {
		pidW = 8
	}
	scopeW := 7
	memW := 5
	upW := 6

	// Fixed width: marker + space + port + sp + proto + sp + [kind+sp] + sp + [proc+sp] + pid + [sp+scope] + [sp+mem] + [sp+up]
	fixed := markerW + 1 + portW + 1 + protoW + 1 + pidW + 1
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
	whatW := innerW - fixed
	if whatW < 10 {
		whatW = 10
	}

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
	hdrPlain := truncateText(strings.Join(hdrParts, " "), innerW)

	lines := make([]string, 0, innerH)
	lines = append(lines, m.theme.tableHeader.Render(hdrPlain))

	if m.loading {
		lines = append(lines, "")
		lines = append(lines, m.theme.muted.Render("Escaneando portas locais..."))
		return renderTitledBox(totalWidth, innerH, "Portas", titleRight, lines, m.theme.borderFocused, m.theme.bright, m.theme.muted)
	}

	if len(m.visible) == 0 {
		msg := "Nenhuma porta encontrada para este filtro."
		if m.lastErr != "" {
			msg = "Falha ao escanear portas: " + m.lastErr
		} else if m.query != "" {
			msg = fmt.Sprintf("Nenhuma porta corresponde a \"%s\".", m.query)
		} else if m.hideSystem {
			msg = "Nenhuma porta de usuário aberta (pressione u para ver sistema)."
		}
		lines = append(lines, "")
		lines = append(lines, m.theme.muted.Render(truncateText(msg, innerW)))
		return renderTitledBox(totalWidth, innerH, "Portas", titleRight, lines, m.theme.borderFocused, m.theme.bright, m.theme.muted)
	}

	end := m.offset + th
	if end > len(m.visible) {
		end = len(m.visible)
	}

	for i := m.offset; i < end; i++ {
		e := m.visible[i]
		selected := i == m.cursor

		marker := m.rowMarker(e, selected)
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
			parts := []string{marker + " " + portStr, protoStr}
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
			plain := padRightWidth(truncateText(strings.Join(parts, " "), innerW), innerW)
			lines = append(lines, m.theme.rowSelected.Render(plain))
			continue
		}

		markerStyle := m.rowMarkerStyle(e)
		portStyle := m.theme.rowNormal
		if e.Pinned {
			portStyle = m.theme.warn.Bold(true)
		} else if e.IsNew {
			portStyle = m.theme.ok.Bold(true)
		} else if e.Process.Unknown {
			portStyle = m.theme.rowMuted
		}
		baseStyle := m.theme.rowNormal
		if e.IsNew {
			baseStyle = m.theme.rowNew
		} else if e.Process.Unknown {
			baseStyle = m.theme.rowMuted
		}

		var row strings.Builder
		row.WriteString(markerStyle.Render(marker))
		row.WriteByte(' ')
		row.WriteString(portStyle.Render(portStr))
		row.WriteByte(' ')
		row.WriteString(m.theme.dim.Render(protoStr))
		if showKind {
			row.WriteByte(' ')
			row.WriteString(m.categoryStyle(kindLabel).Render(kindStr))
		}
		row.WriteByte(' ')
		row.WriteString(baseStyle.Render(whatStr))
		if showProc {
			row.WriteByte(' ')
			row.WriteString(m.theme.muted.Render(procStr))
		}
		row.WriteByte(' ')
		row.WriteString(baseStyle.Render(pidStr))
		if showScope {
			row.WriteByte(' ')
			row.WriteString(m.exposureStyle(scopeLabel).Render(scopeStr))
		}
		if showMem {
			row.WriteByte(' ')
			row.WriteString(m.theme.muted.Render(memStr))
		}
		if showUp {
			row.WriteByte(' ')
			row.WriteString(m.theme.dim.Render(upStr))
		}
		lines = append(lines, row.String())
	}

	return renderTitledBox(totalWidth, innerH, "Portas", titleRight, lines, m.theme.borderFocused, m.theme.bright, m.theme.muted)
}

func (m Model) rowMarker(e model.PortEntry, selected bool) string {
	switch {
	case selected:
		return "▸"
	case e.Pinned:
		return "★"
	case e.IsNew:
		return "+"
	case e.ContainerAmbiguous || (e.Process.IsSystem && !e.Process.Unknown):
		return "!"
	default:
		return " "
	}
}

func (m Model) rowMarkerStyle(e model.PortEntry) lipgloss.Style {
	switch {
	case e.Pinned:
		return m.theme.warn
	case e.IsNew:
		return m.theme.ok
	case e.ContainerAmbiguous:
		return m.theme.warn
	case e.Process.IsSystem && !e.Process.Unknown:
		return m.theme.danger
	default:
		return m.theme.dim
	}
}

func (m Model) categoryStyle(kind string) lipgloss.Style {
	switch kind {
	case "dev":
		return m.theme.dev
	case "docker":
		return m.theme.docker
	case "infra":
		return m.theme.infra
	default:
		return m.theme.dim
	}
}

func (m Model) exposureStyle(exp string) lipgloss.Style {
	switch exp {
	case "rede":
		return m.theme.warn
	case "local":
		return m.theme.dim
	default:
		return m.theme.muted
	}
}

func (m Model) renderInspectorPanel(width int) string {
	th := m.tableHeight()
	innerH := th + 1
	innerW := width - 4
	e, ok := m.selectedEntry()
	if !ok {
		lines := []string{
			m.theme.muted.Render("Selecione uma porta"),
			m.theme.muted.Render("para ver os detalhes."),
		}
		return renderTitledBox(width, innerH, "Detalhes", "", lines, m.theme.border, m.theme.muted, m.theme.dim)
	}
	rightTitle := fmt.Sprintf("%d/%s", e.Port, strings.ToUpper(string(e.Protocol)))
	lines := strings.Split(m.formatDetails(e, innerW), "\n")
	if len(lines) > innerH && innerH > 0 {
		lines = append(lines[:innerH-1], m.theme.muted.Render("↓ mais detalhes (enter)"))
	}
	return renderTitledBox(width, innerH, "Detalhes", rightTitle, lines, m.theme.border, m.theme.bright, m.theme.muted)
}

func (m Model) formatDetails(e model.PortEntry, width int) string {
	if width < 16 {
		width = 16
	}
	labelW := 10
	valW := maxInt(width-labelW-1, 10)
	kv := func(label, val string) string {
		if val == "" {
			val = "-"
		}
		return m.theme.inspectorLabel.Render(padRightWidth(label, labelW)) + " " + m.theme.inspectorVal.Render(truncateText(val, valW))
	}

	var lines []string
	title := fmt.Sprintf("Porta %d/%s", e.Port, strings.ToUpper(string(e.Protocol)))
	if e.Service != "" {
		title += " · " + e.Service
	}
	lines = append(lines, m.theme.bright.Render(truncateText(title, width)))
	if e.Description != "" {
		lines = append(lines, m.theme.muted.Render(wrapText(e.Description, width)))
	}
	lines = append(lines, m.theme.headerRule.Render(strings.Repeat("─", width)))

	lines = append(lines, m.theme.inspectorSect.Render("Acesso"))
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
		lines = append(lines, m.theme.docker.Bold(true).Render("Container ("+runtime+")"))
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
		lines = append(lines, m.theme.warn.Bold(true).Render("Container ambíguo"))
		lines = append(lines, m.theme.muted.Render(wrapText("Múltiplos containers coincidem com este socket; ação automática bloqueada.", width)))
		for _, c := range e.ContainerCandidates {
			if c != nil {
				lines = append(lines, m.theme.muted.Render(truncateText("  - "+c.Name+" ("+c.ID+")", width)))
			}
		}
	}

	if e.ProjectHint != "" || e.Process.CWD != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.inspectorSect.Render("Origem"))
		if e.ProjectHint != "" {
			lines = append(lines, kv("Projeto", e.ProjectHint))
		}
		if e.Process.CWD != "" {
			lines = append(lines, m.theme.muted.Render(wrapText(shortenHome(e.Process.CWD), width)))
		}
	}

	lines = append(lines, "")
	lines = append(lines, m.theme.inspectorSect.Render("Processo"))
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
		lines = append(lines, m.theme.warn.Render("PID protegido pelo sistema."))
		lines = append(lines, m.theme.muted.Render("Rode: sudo porthavn"))
	}

	if e.Process.Cmdline != "" {
		lines = append(lines, "")
		lines = append(lines, m.theme.inspectorSect.Render("Comando"))
		lines = append(lines, m.theme.muted.Render(wrapText(e.Process.Cmdline, width)))
	}

	if e.Process.DangerWhy != "" {
		lines = append(lines, "")
		style := m.theme.warn
		if e.Process.IsSystem {
			style = m.theme.danger
		}
		lines = append(lines, style.Render(wrapText("Aviso: "+e.Process.DangerWhy, width)))
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderStatusLine() string {
	var line string
	switch {
	case m.toast != "":
		switch m.toastLevel {
		case toastSuccess:
			line = " " + m.theme.toastOk.Render(m.toast)
		case toastWarning:
			line = " " + m.theme.toastWarn.Render(m.toast)
		case toastError:
			line = " " + m.theme.toastErr.Render(m.toast)
		default:
			line = " " + m.theme.dev.Render(m.toast)
		}
	case m.lastErr != "":
		line = " " + m.theme.toastErr.Render("erro: "+m.lastErr)
	case m.snapshot.Warning != "":
		line = " " + m.theme.muted.Render(m.snapshot.Warning)
	case m.snapshot.Source != "":
		line = " " + m.theme.dim.Render(fmt.Sprintf("fonte: %s  atualizado %s", m.snapshot.Source, m.snapshot.Timestamp.Format("15:04:05")))
	default:
		line = " "
	}
	return truncateANSI(line, m.width)
}

func (m Model) renderFooter(sideBySide bool) string {
	hint := func(k, desc string) string {
		return m.theme.keyCap.Render(k) + " " + m.theme.footerText.Render(desc)
	}
	tail := []string{hint("?", "ajuda"), hint("q", "sair")}
	candidates := make([]string, 0, 12)
	if !sideBySide {
		candidates = append(candidates, hint("enter", "detalhes"))
	}
	candidates = append(candidates,
		hint("/", "buscar"),
		hint("tab", "filtro"),
		hint("x", "parar"),
		hint("X", "forçar"),
		hint("b", "diff"),
		hint("f", "fixar"),
		hint("c", "copiar"),
		hint("n", "livre"),
		hint("s", "ordenar"),
		hint("u", "sistema"),
	)

	sep := "  "
	sepW := len(sep)
	maxW := m.width - 2
	tailW := lipgloss.Width(strings.Join(tail, sep))
	if maxW <= tailW {
		return truncateANSI(" "+strings.Join(tail, sep), m.width)
	}

	chosen := make([]string, 0, len(candidates)+len(tail))
	used := 0
	for _, c := range candidates {
		cw := lipgloss.Width(c)
		need := cw
		if len(chosen) > 0 {
			need += sepW
		}
		if used+need+sepW+tailW > maxW {
			break
		}
		chosen = append(chosen, c)
		used += need
	}
	chosen = append(chosen, tail...)
	return truncateANSI(" "+strings.Join(chosen, sep), m.width)
}

func (m Model) modalWidth(preferred int) int {
	// Outer border adds 2 chars; keep at least 2 cols breathing room on narrow terminals.
	maxOuter := maxInt(m.width-4, 24)
	outer := minInt(preferred, maxOuter)
	return maxInt(outer-2, 20)
}

func (m Model) renderKillModal() string {
	plan := m.currentKillPlan()
	e := plan.Entry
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

	contentW := m.modalWidth(66) - 4 // Padding(1, 2)
	var b strings.Builder
	b.WriteString(m.theme.danger.Bold(true).Render(truncateText(fmt.Sprintf("Prévia: liberar porta %d/%s?", plan.Port, strings.ToUpper(string(plan.Protocol))), contentW)))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("Alvo:   %s\n", m.theme.bright.Render(truncateText(plan.DisplayName, maxInt(contentW-8, 12)))))
	if len(m.killOwners) > 1 {
		b.WriteString(fmt.Sprintf("Dono:   %d/%d (tab alterna entre %d donos)\n",
			m.killOwnerIdx+1, len(m.killOwners), len(m.killOwners)))
	}
	if e.Description != "" {
		b.WriteString(fmt.Sprintf("Info:   %s\n", m.theme.muted.Render(truncateText(e.Description, maxInt(contentW-8, 12)))))
	}
	if plan.PID > 0 {
		b.WriteString(fmt.Sprintf("PID:    %d\n", plan.PID))
	}
	if e.Process.CWD != "" {
		b.WriteString(fmt.Sprintf("Dir:    %s\n", truncateText(shortenHome(e.Process.CWD), maxInt(contentW-8, 12))))
	}
	b.WriteString(fmt.Sprintf("Ação:   %s\n", m.theme.warn.Render(truncateText(modeText, maxInt(contentW-8, 12)))))

	if !plan.UseDocker && plan.Tree {
		if len(plan.Descendants) > 0 {
			desc := make([]string, len(plan.Descendants))
			for i, p := range plan.Descendants {
				desc[i] = strconv.Itoa(p)
			}
			b.WriteString(wrapText("Filhos: "+strings.Join(desc, ", "), contentW) + "\n")
		}
		if plan.Warning != "" {
			b.WriteString(m.theme.warn.Render(wrapText("Aviso: "+plan.Warning, contentW)) + "\n")
		}
	}

	if plan.ContainerAmbiguous {
		b.WriteString("\n" + m.theme.danger.Render(wrapText("Atenção: "+plan.BlockedReason+" — ação automática bloqueada", contentW)) + "\n")
	} else if plan.BlockedReason != "" {
		b.WriteString("\n" + m.theme.danger.Render(wrapText("Bloqueio: "+plan.BlockedReason, contentW)) + "\n")
	}

	if e.Process.IsSystem && e.Process.DangerWhy != "" {
		b.WriteString("\n" + m.theme.danger.Render(wrapText("Atenção: processo de sistema ("+e.Process.DangerWhy+")", contentW)) + "\n")
	}

	b.WriteString("\n")
	var actions []string
	if plan.Action == "blocked" {
		if len(m.killOwners) > 1 {
			actions = append(actions, m.theme.keyCap.Render("tab")+" dono")
		}
		actions = append(actions, m.theme.keyCap.Render("esc")+" fechar")
	} else {
		actions = append(actions,
			m.theme.keyCap.Render("enter/y")+" confirmar",
			m.theme.keyCap.Render("f")+" força",
		)
		if len(m.killOwners) > 1 {
			actions = append(actions, m.theme.keyCap.Render("tab")+" dono")
		}
		if e.Container != nil && !e.ContainerAmbiguous {
			actions = append(actions, m.theme.keyCap.Render("d")+" docker")
		} else {
			actions = append(actions, m.theme.keyCap.Render("t")+" árvore")
		}
		actions = append(actions, m.theme.keyCap.Render("esc")+" cancelar")
	}
	b.WriteString(m.theme.muted.Render(strings.Join(actions, "  ")))

	return m.theme.modalDanger.Width(m.modalWidth(66)).Render(b.String())
}

func (m Model) renderInspectModal() string {
	e, ok := m.selectedEntry()
	if !ok {
		return m.theme.modalInfo.Width(m.modalWidth(50)).Render(m.theme.muted.Render("Porta encerrada.\n\nesc fechar"))
	}
	w := m.modalWidth(76)
	contentW := maxInt(w-4, 16)
	body := m.formatDetails(e, contentW)
	maxBodyH := maxInt(m.height-8, 4)
	lines := strings.Split(body, "\n")
	scrollable := len(lines) > maxBodyH
	scroll := m.inspectScroll
	if maxScroll := maxInt(len(lines)-maxBodyH, 0); scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	end := minInt(scroll+maxBodyH, len(lines))
	visibleLines := lines[scroll:end]

	out := strings.Join(visibleLines, "\n")
	footer := "x parar  X forçar  c URL  C cmd  Y PID  esc fechar"
	if scrollable {
		footer = "↑/↓ rolar  " + footer
	}
	out += "\n\n" + m.theme.muted.Render(truncateText(footer, contentW))
	return m.theme.modalInfo.Width(w).Render(out)
}

func (m Model) renderFreePortsModal() string {
	w := m.modalWidth(58)
	contentW := maxInt(w-4, 16)
	pinned := m.cfg.PinnedSet()
	var b strings.Builder
	b.WriteString(m.theme.bright.Render(truncateText(fmt.Sprintf("Próximas portas livres (a partir de %d)", m.freeStart), contentW)))
	b.WriteString("\n\n")
	switch {
	case m.freeLoading:
		b.WriteString(m.theme.muted.Render("Buscando..."))
	case len(m.freeList) == 0:
		b.WriteString(m.theme.muted.Render("Nenhuma porta livre encontrada nesta faixa."))
	default:
		for i, p := range m.freeList {
			selected := i == m.freeCursor
			prefix := "  "
			if selected {
				prefix = "▸ "
			}
			pinMark := ""
			if pinned[p] {
				pinMark = " ★"
			}
			line := fmt.Sprintf("%s%d%s  http://localhost:%d", prefix, p, pinMark, p)
			line = truncateText(line, contentW)
			if selected {
				b.WriteString(m.theme.ok.Bold(true).Render(line))
			} else {
				b.WriteString(m.theme.text.Render(line))
			}
			b.WriteByte('\n')
		}
	}
	b.WriteString("\n" + m.theme.muted.Render(truncateText("c copiar  f fixar  +/- ±100  [/] ±1000  r atualizar  esc fechar", contentW)))
	return m.theme.modalInfo.Width(w).Render(b.String())
}

func (m Model) renderDiffModal() string {
	w := m.modalWidth(78)
	contentW := maxInt(w-4, 20)
	maxBodyH := maxInt(m.height-9, 4)

	title := "Comparação de portas"
	if m.diffProject != "" {
		title += " · " + m.diffProject
	}

	var body []string
	switch {
	case m.diffErr != "":
		body = append(body, m.theme.danger.Render(wrapText("Erro ao ler referência: "+m.diffErr, contentW)))
		body = append(body, "")
		body = append(body, m.theme.muted.Render("Pressione s para sobrescrever com o estado atual."))
	case m.diffBaseline == nil:
		body = append(body, m.theme.muted.Render("Nenhuma referência salva para este projeto."))
		body = append(body, m.theme.muted.Render("Pressione s para salvar o estado atual como referência."))
	case m.diffResult == nil || !m.diffResult.HasChanges:
		unchanged := 0
		if m.diffResult != nil {
			unchanged = m.diffResult.Unchanged
		}
		body = append(body, m.theme.dim.Render(fmt.Sprintf("Base salva em %s (%d portas)", m.diffBaseline.SavedAt.Format("02/01 15:04:05"), len(m.diffBaseline.Entries))))
		body = append(body, "")
		body = append(body, m.theme.ok.Render(fmt.Sprintf("Nenhuma alteração detectada (%d inalterada(s)).", unchanged)))
	default:
		diff := m.diffResult
		body = append(body, m.theme.dim.Render(fmt.Sprintf("Base salva em %s", m.diffBaseline.SavedAt.Format("02/01 15:04:05"))))
		if len(diff.ExposureChanges) > 0 {
			body = append(body, "")
			body = append(body, m.theme.inspectorSect.Render("Exposição alterada"))
			for _, ch := range diff.ExposureChanges {
				label := ch.Service
				if label == "" {
					label = ch.ContainerName
				}
				if label == "" {
					label = ch.ProcessName
				}
				if label == "" {
					label = "-"
				}
				line := fmt.Sprintf("~ %d/%s  %s -> %s  %s", ch.Port, ch.Protocol, ch.BeforeExposure, ch.AfterExposure, label)
				style := m.theme.text
				if ch.LocalToAll {
					line += " (local -> rede)"
					style = m.theme.danger
				} else if ch.Escalated {
					line += " (ampliada)"
					style = m.theme.warn
				}
				body = append(body, style.Render(truncateText(line, contentW)))
			}
		}
		if len(diff.Added) > 0 {
			body = append(body, "")
			body = append(body, m.theme.inspectorSect.Render("Novas"))
			for _, e := range diff.Added {
				label := diffEntryLabel(e.ContainerName, e.Service, e.ProcessName)
				line := fmt.Sprintf("+ %d/%s  [%s]  %s", e.Port, e.Protocol, e.Exposure, label)
				body = append(body, m.theme.ok.Render(truncateText(line, contentW)))
			}
		}
		if len(diff.Removed) > 0 {
			body = append(body, "")
			body = append(body, m.theme.inspectorSect.Render("Ausentes"))
			for _, e := range diff.Removed {
				label := diffEntryLabel(e.ContainerName, e.Service, e.ProcessName)
				line := fmt.Sprintf("- %d/%s  [%s]  %s", e.Port, e.Protocol, e.Exposure, label)
				body = append(body, m.theme.muted.Render(truncateText(line, contentW)))
			}
		}
		body = append(body, "")
		body = append(body, m.theme.dim.Render(fmt.Sprintf("Inalteradas: %d", diff.Unchanged)))
	}

	scrollable := len(body) > maxBodyH
	scroll := m.diffScroll
	if maxScroll := maxInt(len(body)-maxBodyH, 0); scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	end := minInt(scroll+maxBodyH, len(body))

	var b strings.Builder
	b.WriteString(m.theme.bright.Render(truncateText(title, contentW)))
	b.WriteString("\n\n")
	b.WriteString(strings.Join(body[scroll:end], "\n"))

	footer := "s salvar  esc fechar"
	if m.diffBaseline != nil {
		footer = "s atualizar  d remover  esc fechar"
	}
	if scrollable {
		footer = "↑/↓ rolar  " + footer
	}
	b.WriteString("\n\n" + m.theme.muted.Render(truncateText(footer, contentW)))
	return m.theme.modalInfo.Width(w).Render(b.String())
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

func (m Model) renderHelpModal() string {
	rows := [][2]string{
		{"j / k / ↑ / ↓", "Navegar na lista"},
		{"g / G / pgup / pgdn", "Início, fim e página"},
		{"ctrl+d / ctrl+u", "Meia página abaixo / acima"},
		{"tab / shift+tab / 1-8", "Alternar abas de filtro"},
		{"/", "Buscar por porta, PID, serviço, projeto ou dir"},
		{"u", "Ocultar / mostrar portas protegidas sem PID"},
		{"enter / i", "Abrir detalhes completos"},
		{"b", "Comparar portas com a referência salva (diff)"},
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
	w := m.modalWidth(74)
	contentW := maxInt(w-4, 24)
	keyW := 23
	if contentW < 50 {
		keyW = 16
	}
	maxRows := maxInt(m.height-9, 3)
	scrollable := len(rows) > maxRows
	scroll := m.helpScroll
	if maxScroll := maxInt(len(rows)-maxRows, 0); scroll > maxScroll {
		scroll = maxScroll
	}
	if scroll < 0 {
		scroll = 0
	}
	end := minInt(scroll+maxRows, len(rows))

	var b strings.Builder
	b.WriteString(m.theme.bright.Render("Atalhos do PortHavn"))
	b.WriteString("\n\n")
	for _, r := range rows[scroll:end] {
		desc := truncateText(r[1], maxInt(contentW-keyW-1, 8))
		b.WriteString(m.theme.keyCap.Render(padRightWidth(truncateText(r[0], keyW), keyW)) + " " + m.theme.text.Render(desc) + "\n")
	}
	footer := "esc ou ? fechar"
	if scrollable {
		footer = "↑/↓ rolar  " + footer
	}
	b.WriteString("\n" + m.theme.muted.Render(truncateText(footer, contentW)))
	return m.theme.modalInfo.Width(w).Render(b.String())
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

// truncateANSI truncates a string to at most maxW display columns while preserving ANSI escape sequences.
func truncateANSI(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	var out strings.Builder
	curW := 0
	inEsc := false
	hasANSI := false
	for i := 0; i < len(s); {
		b := s[i]
		if inEsc {
			out.WriteByte(b)
			if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') {
				inEsc = false
			}
			i++
			continue
		}
		if b == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			inEsc = true
			hasANSI = true
			out.WriteByte(b)
			i++
			continue
		}
		r, rLen := utf8.DecodeRuneInString(s[i:])
		rw := lipgloss.Width(string(r))
		if curW+rw > maxW {
			break
		}
		out.WriteRune(r)
		curW += rw
		i += rLen
	}
	if hasANSI {
		out.WriteString("\x1b[0m")
	}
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
