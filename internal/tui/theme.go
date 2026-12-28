package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Theme defines the visual palette for PortHavn, aligned with Ygg's 13 built-in themes.
type Theme struct {
	ID             string
	Name           string
	Description    string
	Accent         color.Color
	BorderInactive color.Color
	Text           color.Color
	TextBright     color.Color
	Muted          color.Color
	SelectionBg    color.Color
	Success        color.Color
	Warning        color.Color
	Danger         color.Color
	Info           color.Color
	Highlight      color.Color
	InvertText     color.Color
}

var builtInThemes = []Theme{
	{
		ID:             "charm",
		Name:           "Ygg Charm",
		Description:    "Roxo Charmtone padrao com alto contraste",
		Accent:         lipgloss.Color("#6B50FF"), // charmtone.Charple
		BorderInactive: lipgloss.Color("#4D4C57"), // charmtone.Iron
		Text:           lipgloss.Color("#FBFBFB"), // charmtone.Soda
		TextBright:     lipgloss.Color("#F7F6FB"), // charmtone.Salt
		Muted:          lipgloss.Color("#605F6B"), // charmtone.Oyster
		SelectionBg:    lipgloss.Color("#3A3943"), // charmtone.Char
		Success:        lipgloss.Color("#12C78F"), // charmtone.Guac
		Warning:        lipgloss.Color("#F5EF34"), // charmtone.Mustard
		Danger:         lipgloss.Color("#FF577D"), // charmtone.Coral
		Info:           lipgloss.Color("#00A4FF"), // charmtone.Malibu
		Highlight:      lipgloss.Color("#FFFAF1"), // charmtone.Butter
		InvertText:     lipgloss.Color("#201F26"), // charmtone.Pepper
	},
	{
		ID:             "catppuccin",
		Name:           "Catppuccin Mocha",
		Description:    "Tons pasteis suaves sobre fundo escuro Mocha",
		Accent:         lipgloss.Color("#cba6f7"),
		BorderInactive: lipgloss.Color("#45475a"),
		Text:           lipgloss.Color("#bac2de"),
		TextBright:     lipgloss.Color("#cdd6f4"),
		Muted:          lipgloss.Color("#7f849c"),
		SelectionBg:    lipgloss.Color("#313244"),
		Success:        lipgloss.Color("#a6e3a1"),
		Warning:        lipgloss.Color("#f9e2af"),
		Danger:         lipgloss.Color("#f38ba8"),
		Info:           lipgloss.Color("#89b4fa"),
		Highlight:      lipgloss.Color("#fab387"),
		InvertText:     lipgloss.Color("#11111b"),
	},
	{
		ID:             "dracula",
		Name:           "Dracula",
		Description:    "Classico vibrante com magenta, ciano e verde neon",
		Accent:         lipgloss.Color("#bd93f9"),
		BorderInactive: lipgloss.Color("#44475a"),
		Text:           lipgloss.Color("#f8f8f2"),
		TextBright:     lipgloss.Color("#ffffff"),
		Muted:          lipgloss.Color("#6272a4"),
		SelectionBg:    lipgloss.Color("#44475a"),
		Success:        lipgloss.Color("#50fa7b"),
		Warning:        lipgloss.Color("#ffb86c"),
		Danger:         lipgloss.Color("#ff5555"),
		Info:           lipgloss.Color("#8be9fd"),
		Highlight:      lipgloss.Color("#f1fa8c"),
		InvertText:     lipgloss.Color("#282a36"),
	},
	{
		ID:             "tokyo-night",
		Name:           "Tokyo Night",
		Description:    "Azul noturno limpo inspirado em neon urbano",
		Accent:         lipgloss.Color("#7aa2f7"),
		BorderInactive: lipgloss.Color("#3b4261"),
		Text:           lipgloss.Color("#a9b1d6"),
		TextBright:     lipgloss.Color("#c0caf5"),
		Muted:          lipgloss.Color("#565f89"),
		SelectionBg:    lipgloss.Color("#292e42"),
		Success:        lipgloss.Color("#9ece6a"),
		Warning:        lipgloss.Color("#e0af68"),
		Danger:         lipgloss.Color("#f7768e"),
		Info:           lipgloss.Color("#7dcfff"),
		Highlight:      lipgloss.Color("#bb9af7"),
		InvertText:     lipgloss.Color("#1a1b26"),
	},
	{
		ID:             "nord",
		Name:           "Nord",
		Description:    "Paleta artica equilibrada e suave para longas sessoes",
		Accent:         lipgloss.Color("#88c0d0"),
		BorderInactive: lipgloss.Color("#434c5e"),
		Text:           lipgloss.Color("#d8dee9"),
		TextBright:     lipgloss.Color("#eceff4"),
		Muted:          lipgloss.Color("#7b88a1"),
		SelectionBg:    lipgloss.Color("#3b4252"),
		Success:        lipgloss.Color("#a3be8c"),
		Warning:        lipgloss.Color("#ebcb8b"),
		Danger:         lipgloss.Color("#bf616a"),
		Info:           lipgloss.Color("#81a1c1"),
		Highlight:      lipgloss.Color("#d08770"),
		InvertText:     lipgloss.Color("#2e3440"),
	},
	{
		ID:             "gruvbox",
		Name:           "Gruvbox Dark",
		Description:    "Retro quente com contraste terroso e ambar",
		Accent:         lipgloss.Color("#fe8019"),
		BorderInactive: lipgloss.Color("#504945"),
		Text:           lipgloss.Color("#ebdbb2"),
		TextBright:     lipgloss.Color("#fbf1c7"),
		Muted:          lipgloss.Color("#928374"),
		SelectionBg:    lipgloss.Color("#3c3836"),
		Success:        lipgloss.Color("#b8bb26"),
		Warning:        lipgloss.Color("#fabd2f"),
		Danger:         lipgloss.Color("#fb4934"),
		Info:           lipgloss.Color("#83a598"),
		Highlight:      lipgloss.Color("#d3869b"),
		InvertText:     lipgloss.Color("#282828"),
	},
	{
		ID:             "aura",
		Name:           "Aura Dark",
		Description:    "Roxo neon e menta vibrante (Dalton Menezes)",
		Accent:         lipgloss.Color("#a277ff"),
		BorderInactive: lipgloss.Color("#3b334b"),
		Text:           lipgloss.Color("#edecee"),
		TextBright:     lipgloss.Color("#ffffff"),
		Muted:          lipgloss.Color("#6d6d6d"),
		SelectionBg:    lipgloss.Color("#29263c"),
		Success:        lipgloss.Color("#61ffca"),
		Warning:        lipgloss.Color("#ffca85"),
		Danger:         lipgloss.Color("#ff6767"),
		Info:           lipgloss.Color("#82e2ff"),
		Highlight:      lipgloss.Color("#f694ff"),
		InvertText:     lipgloss.Color("#15141b"),
	},
	{
		ID:             "houston",
		Name:           "Houston (Astro)",
		Description:    "Tema espacial oficial do Astro com azul e menta",
		Accent:         lipgloss.Color("#54b9ff"),
		BorderInactive: lipgloss.Color("#343942"),
		Text:           lipgloss.Color("#eef0f9"),
		TextBright:     lipgloss.Color("#ffffff"),
		Muted:          lipgloss.Color("#858b98"),
		SelectionBg:    lipgloss.Color("#23262e"),
		Success:        lipgloss.Color("#4bf3c8"),
		Warning:        lipgloss.Color("#ffd493"),
		Danger:         lipgloss.Color("#f4587e"),
		Info:           lipgloss.Color("#acafff"),
		Highlight:      lipgloss.Color("#cc75f4"),
		InvertText:     lipgloss.Color("#17191e"),
	},
	{
		ID:             "one-dark",
		Name:           "One Dark",
		Description:    "Classico equilibrado do Atom / VS Code",
		Accent:         lipgloss.Color("#61afef"),
		BorderInactive: lipgloss.Color("#3e4451"),
		Text:           lipgloss.Color("#abb2bf"),
		TextBright:     lipgloss.Color("#e6edf3"),
		Muted:          lipgloss.Color("#5c6370"),
		SelectionBg:    lipgloss.Color("#2c313c"),
		Success:        lipgloss.Color("#98c379"),
		Warning:        lipgloss.Color("#e5c07b"),
		Danger:         lipgloss.Color("#e06c75"),
		Info:           lipgloss.Color("#56b6c2"),
		Highlight:      lipgloss.Color("#c678dd"),
		InvertText:     lipgloss.Color("#21252b"),
	},
	{
		ID:             "rose-pine",
		Name:           "Rose Pine",
		Description:    "Minimalismo elegante com lavanda e rosa fosco",
		Accent:         lipgloss.Color("#c4a7e7"),
		BorderInactive: lipgloss.Color("#403d52"),
		Text:           lipgloss.Color("#e0def4"),
		TextBright:     lipgloss.Color("#faf4ed"),
		Muted:          lipgloss.Color("#908caa"),
		SelectionBg:    lipgloss.Color("#26233a"),
		Success:        lipgloss.Color("#9ccfd8"),
		Warning:        lipgloss.Color("#f6c177"),
		Danger:         lipgloss.Color("#eb6f92"),
		Info:           lipgloss.Color("#31748f"),
		Highlight:      lipgloss.Color("#ebbcba"),
		InvertText:     lipgloss.Color("#191724"),
	},
	{
		ID:             "kanagawa",
		Name:           "Kanagawa Wave",
		Description:    "Inspirado na arte japonesa de Hokusai, suave e nitido",
		Accent:         lipgloss.Color("#7e9cd8"),
		BorderInactive: lipgloss.Color("#363646"),
		Text:           lipgloss.Color("#dcd7ba"),
		TextBright:     lipgloss.Color("#f2ecbc"),
		Muted:          lipgloss.Color("#727169"),
		SelectionBg:    lipgloss.Color("#2a2a37"),
		Success:        lipgloss.Color("#98bb6c"),
		Warning:        lipgloss.Color("#e6c384"),
		Danger:         lipgloss.Color("#e46876"),
		Info:           lipgloss.Color("#7fb4ca"),
		Highlight:      lipgloss.Color("#957fb8"),
		InvertText:     lipgloss.Color("#1f1f28"),
	},
	{
		ID:             "github-dark",
		Name:           "GitHub Dark",
		Description:    "Visual familiar do GitHub com azul e verde nitidos",
		Accent:         lipgloss.Color("#58a6ff"),
		BorderInactive: lipgloss.Color("#30363d"),
		Text:           lipgloss.Color("#c9d1d9"),
		TextBright:     lipgloss.Color("#f0f6fc"),
		Muted:          lipgloss.Color("#8b949e"),
		SelectionBg:    lipgloss.Color("#21262d"),
		Success:        lipgloss.Color("#3fb950"),
		Warning:        lipgloss.Color("#d29922"),
		Danger:         lipgloss.Color("#f85149"),
		Info:           lipgloss.Color("#79c0ff"),
		Highlight:      lipgloss.Color("#d2a8ff"),
		InvertText:     lipgloss.Color("#0d1117"),
	},
	{
		ID:             "monokai",
		Name:           "Monokai",
		Description:    "Iconico alto contraste com magenta, lima e ciano",
		Accent:         lipgloss.Color("#f92672"),
		BorderInactive: lipgloss.Color("#49483e"),
		Text:           lipgloss.Color("#f8f8f2"),
		TextBright:     lipgloss.Color("#ffffff"),
		Muted:          lipgloss.Color("#75715e"),
		SelectionBg:    lipgloss.Color("#3e3d32"),
		Success:        lipgloss.Color("#a6e22e"),
		Warning:        lipgloss.Color("#e6db74"),
		Danger:         lipgloss.Color("#f92672"),
		Info:           lipgloss.Color("#66d9ef"),
		Highlight:      lipgloss.Color("#ae81ff"),
		InvertText:     lipgloss.Color("#272822"),
	},
}

func availableThemes() []Theme {
	out := make([]Theme, len(builtInThemes))
	copy(out, builtInThemes)
	return out
}

func lookupTheme(id string) Theme {
	target := strings.ToLower(strings.TrimSpace(id))
	for _, th := range builtInThemes {
		if th.ID == target {
			return th
		}
	}
	return builtInThemes[0]
}

func themeIndex(id string) int {
	target := strings.ToLower(strings.TrimSpace(id))
	for i, th := range builtInThemes {
		if th.ID == target {
			return i
		}
	}
	return 0
}
