package tui

import (
	"context"
	"os/exec"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

type clipboardDoneMsg struct {
	label string
	tool  string
}

// copyToClipboardCmd copies text asynchronously via native clipboard tools
// and emits OSC 52 through Bubble Tea v2's renderer (tea.SetClipboard),
// never blocking Update or writing raw escape codes to os.Stdout.
func copyToClipboardCmd(text, label string) tea.Cmd {
	return tea.Batch(
		tea.SetClipboard(text),
		func() tea.Msg {
			tool := copyWithNativeTool(text)
			if tool == "" {
				tool = "osc52"
			}
			return clipboardDoneMsg{label: label, tool: tool}
		},
	)
}

func copyWithNativeTool(text string) string {
	candidates := [][]string{
		{"pbcopy"},
		{"wl-copy"},
		{"xclip", "-selection", "clipboard"},
		{"xsel", "--clipboard", "--input"},
	}
	for _, c := range candidates {
		path, err := exec.LookPath(c[0])
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		cmd := exec.CommandContext(ctx, path, c[1:]...)
		cmd.Stdin = strings.NewReader(text)
		err = cmd.Run()
		cancel()
		if err == nil {
			return c[0]
		}
	}
	return ""
}
