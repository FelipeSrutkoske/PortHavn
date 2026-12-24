package tui

import "github.com/charmbracelet/lipgloss"

// Sober, high-contrast dark palette inspired by Tokyo Night / Catppuccin Mocha.
var (
	colorBgSubtle  = lipgloss.Color("#1A1B26")
	colorSurface   = lipgloss.Color("#24283B")
	colorBorder    = lipgloss.Color("#3B4261")
	colorBorderHi  = lipgloss.Color("#7AA2F7")
	colorText      = lipgloss.Color("#C0CAF5")
	colorTextBright = lipgloss.Color("#E5E9F0")
	colorMuted     = lipgloss.Color("#6C7496")
	colorAccent    = lipgloss.Color("#7AA2F7") // soft blue
	colorCyan      = lipgloss.Color("#7DCFFF") // port numbers
	colorGreen     = lipgloss.Color("#9ECE6A") // live / free / ok
	colorAmber     = lipgloss.Color("#E0AF68") // docker / warning / pinned
	colorRed       = lipgloss.Color("#F7768E") // danger / sigkill / error
)

type theme struct {
	appTitle       lipgloss.Style
	muted          lipgloss.Style
	text           lipgloss.Style
	bright         lipgloss.Style
	accent         lipgloss.Style
	port           lipgloss.Style
	green          lipgloss.Style
	amber          lipgloss.Style
	red            lipgloss.Style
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
	inspectorLabel lipgloss.Style
	inspectorVal   lipgloss.Style
}

func newTheme() theme {
	return theme{
		appTitle:    lipgloss.NewStyle().Bold(true).Foreground(colorTextBright),
		muted:       lipgloss.NewStyle().Foreground(colorMuted),
		text:        lipgloss.NewStyle().Foreground(colorText),
		bright:      lipgloss.NewStyle().Bold(true).Foreground(colorTextBright),
		accent:      lipgloss.NewStyle().Foreground(colorAccent),
		port:        lipgloss.NewStyle().Bold(true).Foreground(colorCyan),
		green:       lipgloss.NewStyle().Foreground(colorGreen),
		amber:       lipgloss.NewStyle().Foreground(colorAmber),
		red:         lipgloss.NewStyle().Foreground(colorRed),
		liveDot:     lipgloss.NewStyle().Foreground(colorGreen),
		pausedDot:   lipgloss.NewStyle().Foreground(colorAmber),
		tabActive:   lipgloss.NewStyle().Bold(true).Foreground(colorTextBright).Underline(true),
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
			Foreground(colorMuted),
		rowSelected: lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorTextBright).
			Bold(true),
		rowNormal: lipgloss.NewStyle().Foreground(colorText),
		rowNew:    lipgloss.NewStyle().Foreground(colorGreen),
		modalDanger: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorRed).
			Background(colorBgSubtle).
			Padding(1, 2),
		modalInfo: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorderHi).
			Background(colorBgSubtle).
			Padding(1, 2),
		keyCap:         lipgloss.NewStyle().Bold(true).Foreground(colorTextBright),
		footerText:     lipgloss.NewStyle().Foreground(colorMuted),
		searchPrompt:   lipgloss.NewStyle().Bold(true).Foreground(colorAccent),
		searchBox:      lipgloss.NewStyle().Foreground(colorTextBright),
		toastOk:        lipgloss.NewStyle().Foreground(colorGreen),
		toastWarn:      lipgloss.NewStyle().Foreground(colorAmber),
		toastErr:       lipgloss.NewStyle().Foreground(colorRed),
		inspectorLabel: lipgloss.NewStyle().Foreground(colorMuted).Width(11),
		inspectorVal:   lipgloss.NewStyle().Foreground(colorText),
	}
}
