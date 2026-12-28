package tui

import "charm.land/lipgloss/v2"

type styles struct {
	theme          Theme
	headerBox      lipgloss.Style
	paneActive     lipgloss.Style
	paneInactive   lipgloss.Style
	brand          lipgloss.Style
	text           lipgloss.Style
	textBright     lipgloss.Style
	muted          lipgloss.Style
	statusLive     lipgloss.Style
	statusPaused   lipgloss.Style
	statusSync     lipgloss.Style
	tabActive      lipgloss.Style
	tabInactive    lipgloss.Style
	tableHeader    lipgloss.Style
	itemNormal     lipgloss.Style
	itemSelected   lipgloss.Style
	itemMuted      lipgloss.Style
	itemNew        lipgloss.Style
	badgeDev       lipgloss.Style
	badgeDocker    lipgloss.Style
	badgeInfra     lipgloss.Style
	badgeSystem    lipgloss.Style
	badgePinned    lipgloss.Style
	badgeNew       lipgloss.Style
	ok             lipgloss.Style
	warn           lipgloss.Style
	danger         lipgloss.Style
	info           lipgloss.Style
	bannerInfo     lipgloss.Style
	bannerWarn     lipgloss.Style
	bannerError    lipgloss.Style
	footer         lipgloss.Style
	cmdBadge       lipgloss.Style
	cmdText        lipgloss.Style
	filterBadge    lipgloss.Style
	modalBox       lipgloss.Style
	modalDangerBox lipgloss.Style
	modalTitle     lipgloss.Style
	modalWarn      lipgloss.Style
	modalOption    lipgloss.Style
	modalOptionSel lipgloss.Style
	emptyState     lipgloss.Style
	sectionHeader  lipgloss.Style
	kvLabel        lipgloss.Style
	kvValue        lipgloss.Style
	keyCap         lipgloss.Style
	scrollTag      lipgloss.Style
}

func defaultStyles() styles {
	return stylesForTheme(lookupTheme("charm"))
}

func stylesForTheme(t Theme) styles {
	return styles{
		theme: t,
		headerBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Accent).
			Padding(0, 1),
		paneActive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Accent).
			Padding(0, 1),
		paneInactive: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.BorderInactive).
			Padding(0, 1),
		brand: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright),
		text: lipgloss.NewStyle().
			Foreground(t.Text),
		textBright: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright),
		muted: lipgloss.NewStyle().
			Foreground(t.Muted),
		statusLive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		statusPaused: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Warning),
		statusSync: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
		tabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Accent).
			Padding(0, 1),
		tabInactive: lipgloss.NewStyle().
			Foreground(t.Muted).
			Padding(0, 1),
		tableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Muted),
		itemNormal: lipgloss.NewStyle().
			Foreground(t.Text),
		itemSelected: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.SelectionBg),
		itemMuted: lipgloss.NewStyle().
			Foreground(t.Muted),
		itemNew: lipgloss.NewStyle().
			Foreground(t.Success),
		badgeDev: lipgloss.NewStyle().
			Foreground(t.Info),
		badgeDocker: lipgloss.NewStyle().
			Foreground(t.Highlight),
		badgeInfra: lipgloss.NewStyle().
			Foreground(t.Success),
		badgeSystem: lipgloss.NewStyle().
			Foreground(t.Danger),
		badgePinned: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Warning),
		badgeNew: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Success),
		ok: lipgloss.NewStyle().
			Foreground(t.Success),
		warn: lipgloss.NewStyle().
			Foreground(t.Warning),
		danger: lipgloss.NewStyle().
			Foreground(t.Danger),
		info: lipgloss.NewStyle().
			Foreground(t.Info),
		bannerInfo: lipgloss.NewStyle().
			Foreground(t.Success),
		bannerWarn: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Warning),
		bannerError: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Danger),
		footer: lipgloss.NewStyle().
			Foreground(t.Muted),
		cmdBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Info).
			Padding(0, 1),
		cmdText: lipgloss.NewStyle().
			Foreground(t.TextBright),
		filterBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.InvertText).
			Background(t.Highlight).
			Padding(0, 1),
		modalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Accent).
			Padding(1, 2),
		modalDangerBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Danger).
			Padding(1, 2),
		modalTitle: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright),
		modalWarn: lipgloss.NewStyle().
			Foreground(t.Warning),
		modalOption: lipgloss.NewStyle().
			Foreground(t.Text).
			Padding(0, 1),
		modalOptionSel: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.TextBright).
			Background(t.Accent).
			Padding(0, 1),
		emptyState: lipgloss.NewStyle().
			Foreground(t.Muted).
			Italic(true),
		sectionHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
		kvLabel: lipgloss.NewStyle().
			Foreground(t.Muted),
		kvValue: lipgloss.NewStyle().
			Foreground(t.TextBright),
		keyCap: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Highlight),
		scrollTag: lipgloss.NewStyle().
			Bold(true).
			Foreground(t.Info),
	}
}
