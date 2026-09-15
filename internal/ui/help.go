package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderHelp() string {
	sections := []struct {
		title string
		keys  [][]string
	}{
		{"Navigation", [][]string{
			{"tab / shift+tab", "Switch tabs forward/back"},
			{"1-5", "Jump to tab directly"},
			{"j / k", "Move up/down in list"},
			{"g / G", "Jump to first/last item"},
		}},
		{"Actions", [][]string{
			{"enter / space", "Open actions menu"},
			{"J / K", "Scroll logs (pauses follow)"},
			{"f", "Pause / resume live logs"},
			{"s", "Start / stop container (up/down)"},
			{"r", "Restart container"},
			{"e", "Shell inside the container (new window)"},
			{"E", "Shell inside the container (this terminal)"},
			{"d", "Remove stopped container"},
			{"space", "Collapse / expand a Compose group"},
			{"s / r / d on group", "Start-stop / restart / remove the whole group"},
			{"p", "System prune (System tab)"},
			{"y", "Confirm destructive action"},
			{"esc", "Close menu/overlay"},
		}},
		{"App", [][]string{
			{"?", "Toggle this help"},
			{"q / ctrl+c", "Quit"},
		}},
	}

	var sb strings.Builder
	sb.WriteString(logoStyle.Render("  DOCKLENS") + "  " +
		lipgloss.NewStyle().Foreground(colorGray).Render("Keyboard Reference") + "\n\n")

	for _, section := range sections {
		sb.WriteString(detailSectionStyle.Render("  "+section.title) + "\n")
		for _, kv := range section.keys {
			k := lipgloss.NewStyle().Foreground(colorCyan).Width(24).Render(kv[0])
			d := lipgloss.NewStyle().Foreground(colorWhite).Render(kv[1])
			sb.WriteString(fmt.Sprintf("  %s  %s\n", k, d))
		}
		sb.WriteString("\n")
	}

	sb.WriteString(keyDescStyle.Render("  Press any key to close"))

	content := helpOverlayStyle.Render(sb.String())

	// Center in terminal
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}
