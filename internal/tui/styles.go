package tui

import "github.com/charmbracelet/lipgloss"

// Restrained Harbor / Slate adaptive palette (supports dark and light terminals).
var (
	colorInk      = lipgloss.AdaptiveColor{Light: "#1F2328", Dark: "#E5E9F0"}
	colorSubtle   = lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#9AA5B8"}
	colorDim      = lipgloss.AdaptiveColor{Light: "#8C959F", Dark: "#5C677B"}
	colorBorder   = lipgloss.AdaptiveColor{Light: "#D0D7DE", Dark: "#3B4252"}
	colorBorderHi = lipgloss.AdaptiveColor{Light: "#4B7095", Dark: "#6C8EAD"}
	colorSelBg    = lipgloss.AdaptiveColor{Light: "#E6EEF8", Dark: "#2B3340"}
	colorSelFg    = lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"}
	colorDev      = lipgloss.AdaptiveColor{Light: "#2B6CB0", Dark: "#7AA2C7"}
	colorDocker   = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#D8B26E"}
	colorInfra    = lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#7FA8A3"}
	colorOk       = lipgloss.AdaptiveColor{Light: "#2E7D32", Dark: "#8FBC8F"}
	colorWarn     = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#D8B26E"}
	colorDanger   = lipgloss.AdaptiveColor{Light: "#C53030", Dark: "#D06A72"}
)

type theme struct {
	brand          lipgloss.Style
	muted          lipgloss.Style
	dim            lipgloss.Style
	text           lipgloss.Style
	bright         lipgloss.Style
	dev            lipgloss.Style
	docker         lipgloss.Style
	infra          lipgloss.Style
	ok             lipgloss.Style
	warn           lipgloss.Style
	danger         lipgloss.Style
	liveDot        lipgloss.Style
	pausedDot      lipgloss.Style
	syncDot        lipgloss.Style
	tabActive      lipgloss.Style
	tabInactive    lipgloss.Style
	headerRule     lipgloss.Style
	border         lipgloss.Style
	borderFocused  lipgloss.Style
	tableHeader    lipgloss.Style
	rowSelected    lipgloss.Style
	rowNormal      lipgloss.Style
	rowMuted       lipgloss.Style
	rowNew         lipgloss.Style
	modalDanger    lipgloss.Style
	modalInfo      lipgloss.Style
	keyCap         lipgloss.Style
	footerText     lipgloss.Style
	searchPrompt   lipgloss.Style
	searchBox      lipgloss.Style
	toastOk        lipgloss.Style
	toastWarn      lipgloss.Style
	toastErr       lipgloss.Style
	inspectorSect  lipgloss.Style
	inspectorLabel lipgloss.Style
	inspectorVal   lipgloss.Style
}

func newTheme() theme {
	return theme{
		brand:       lipgloss.NewStyle().Bold(true).Foreground(colorInk),
		muted:       lipgloss.NewStyle().Foreground(colorSubtle),
		dim:         lipgloss.NewStyle().Foreground(colorDim),
		text:        lipgloss.NewStyle().Foreground(colorInk),
		bright:      lipgloss.NewStyle().Bold(true).Foreground(colorInk),
		dev:         lipgloss.NewStyle().Foreground(colorDev),
		docker:      lipgloss.NewStyle().Foreground(colorDocker),
		infra:       lipgloss.NewStyle().Foreground(colorInfra),
		ok:          lipgloss.NewStyle().Foreground(colorOk),
		warn:        lipgloss.NewStyle().Foreground(colorWarn),
		danger:      lipgloss.NewStyle().Foreground(colorDanger),
		liveDot:     lipgloss.NewStyle().Foreground(colorOk),
		pausedDot:   lipgloss.NewStyle().Foreground(colorWarn),
		syncDot:     lipgloss.NewStyle().Foreground(colorDev),
		tabActive:   lipgloss.NewStyle().Bold(true).Foreground(colorInk).Underline(true),
		tabInactive: lipgloss.NewStyle().Foreground(colorSubtle),
		headerRule:  lipgloss.NewStyle().Foreground(colorBorder),
		border:      lipgloss.NewStyle().Foreground(colorBorder),
		borderFocused: lipgloss.NewStyle().
			Foreground(colorBorderHi),
		tableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorSubtle),
		rowSelected: lipgloss.NewStyle().
			Background(colorSelBg).
			Foreground(colorSelFg).
			Bold(true),
		rowNormal: lipgloss.NewStyle().Foreground(colorInk),
		rowMuted:  lipgloss.NewStyle().Foreground(colorSubtle),
		rowNew:    lipgloss.NewStyle().Foreground(colorOk),
		modalDanger: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(colorDanger).
			Padding(1, 2),
		modalInfo: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(colorBorderHi).
			Padding(1, 2),
		keyCap:         lipgloss.NewStyle().Bold(true).Foreground(colorInk),
		footerText:     lipgloss.NewStyle().Foreground(colorSubtle),
		searchPrompt:   lipgloss.NewStyle().Bold(true).Foreground(colorDev),
		searchBox:      lipgloss.NewStyle().Foreground(colorInk),
		toastOk:        lipgloss.NewStyle().Foreground(colorOk),
		toastWarn:      lipgloss.NewStyle().Foreground(colorWarn),
		toastErr:       lipgloss.NewStyle().Foreground(colorDanger),
		inspectorSect:  lipgloss.NewStyle().Bold(true).Foreground(colorSubtle),
		inspectorLabel: lipgloss.NewStyle().Foreground(colorSubtle),
		inspectorVal:   lipgloss.NewStyle().Foreground(colorInk),
	}
}
