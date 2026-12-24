package tui

import "github.com/charmbracelet/lipgloss"

// Nordic Fjord / Harbor palette inspired by Nord.
var (
	colorBgSubtle   = lipgloss.Color("#1E222A")
	colorSurface    = lipgloss.Color("#2E3440")
	colorBorder     = lipgloss.Color("#3B4252")
	colorBorderHi   = lipgloss.Color("#88C0D0")
	colorFrost      = lipgloss.Color("#ECEFF4")
	colorText       = lipgloss.Color("#D8DEE9")
	colorMuted      = lipgloss.Color("#7B88A1")
	colorDim        = lipgloss.Color("#566074")
	colorFjord      = lipgloss.Color("#88C0D0") // dev / ports / primary accent
	colorDeepFjord  = lipgloss.Color("#81A1C1") // secondary blue
	colorAurora     = lipgloss.Color("#A3BE8C") // live / free / infra / new
	colorAmber      = lipgloss.Color("#EBCB8B") // docker / pinned / warning
	colorCoral      = lipgloss.Color("#BF616A") // danger / sigkill / error
)

type theme struct {
	brand          lipgloss.Style
	brandSub       lipgloss.Style
	muted          lipgloss.Style
	dim            lipgloss.Style
	text           lipgloss.Style
	bright         lipgloss.Style
	fjord          lipgloss.Style
	blue           lipgloss.Style
	aurora         lipgloss.Style
	amber          lipgloss.Style
	coral          lipgloss.Style
	liveDot        lipgloss.Style
	pausedDot      lipgloss.Style
	tabActive      lipgloss.Style
	tabInactive    lipgloss.Style
	headerRule     lipgloss.Style
	panel          lipgloss.Style
	panelFocused   lipgloss.Style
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
	legendGlyphDev lipgloss.Style
}

func newTheme() theme {
	return theme{
		brand:       lipgloss.NewStyle().Bold(true).Foreground(colorFrost),
		brandSub:    lipgloss.NewStyle().Foreground(colorFjord),
		muted:       lipgloss.NewStyle().Foreground(colorMuted),
		dim:         lipgloss.NewStyle().Foreground(colorDim),
		text:        lipgloss.NewStyle().Foreground(colorText),
		bright:      lipgloss.NewStyle().Bold(true).Foreground(colorFrost),
		fjord:       lipgloss.NewStyle().Foreground(colorFjord),
		blue:        lipgloss.NewStyle().Foreground(colorDeepFjord),
		aurora:      lipgloss.NewStyle().Foreground(colorAurora),
		amber:       lipgloss.NewStyle().Foreground(colorAmber),
		coral:       lipgloss.NewStyle().Foreground(colorCoral),
		liveDot:     lipgloss.NewStyle().Foreground(colorAurora),
		pausedDot:   lipgloss.NewStyle().Foreground(colorAmber),
		tabActive:   lipgloss.NewStyle().Bold(true).Foreground(colorFrost).Underline(true),
		tabInactive: lipgloss.NewStyle().Foreground(colorMuted),
		headerRule:  lipgloss.NewStyle().Foreground(colorBorder),
		panel: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1),
		panelFocused: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorderHi).
			Padding(0, 1),
		tableHeader: lipgloss.NewStyle().
			Bold(true).
			Foreground(colorDeepFjord),
		rowSelected: lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorFrost).
			Bold(true),
		rowNormal: lipgloss.NewStyle().Foreground(colorText),
		rowMuted:  lipgloss.NewStyle().Foreground(colorMuted),
		rowNew:    lipgloss.NewStyle().Foreground(colorAurora),
		modalDanger: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCoral).
			Background(colorBgSubtle).
			Padding(1, 2),
		modalInfo: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorderHi).
			Background(colorBgSubtle).
			Padding(1, 2),
		keyCap:         lipgloss.NewStyle().Bold(true).Foreground(colorFrost),
		footerText:     lipgloss.NewStyle().Foreground(colorMuted),
		searchPrompt:   lipgloss.NewStyle().Bold(true).Foreground(colorFjord),
		searchBox:      lipgloss.NewStyle().Foreground(colorFrost),
		toastOk:        lipgloss.NewStyle().Foreground(colorAurora),
		toastWarn:      lipgloss.NewStyle().Foreground(colorAmber),
		toastErr:       lipgloss.NewStyle().Foreground(colorCoral),
		inspectorSect:  lipgloss.NewStyle().Bold(true).Foreground(colorDeepFjord),
		inspectorLabel: lipgloss.NewStyle().Foreground(colorMuted).Width(10),
		inspectorVal:   lipgloss.NewStyle().Foreground(colorText),
		legendGlyphDev: lipgloss.NewStyle().Foreground(colorFjord),
	}
}
