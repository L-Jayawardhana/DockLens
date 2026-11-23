package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// helpLines returns the help text, one entry per line.
func helpLines() []string {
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
			{"p", "Prune unused data (System tab)"},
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
			k := lipgloss.NewStyle().Foreground(colorCyan).Width(20).Render(kv[0])
			d := lipgloss.NewStyle().Foreground(colorWhite).Render(kv[1])
			sb.WriteString(fmt.Sprintf("  %s  %s\n", k, d))
		}
		sb.WriteString("\n")
	}

	return strings.Split(strings.TrimRight(sb.String(), "\n"), "\n")
}

// helpVisibleRows is how many help lines fit: the overlay's border and
// padding take 4 rows, the blank line and hint below the text 2.
func (m Model) helpVisibleRows() int { return max(m.height-6, 1) }

// helpScrollMax is the largest scroll offset; 0 when everything fits.
func (m Model) helpScrollMax() int { return max(len(helpLines())-m.helpVisibleRows(), 0) }

// handleHelpKey scrolls the help when it doesn't fit; other keys close it.
func (m Model) handleHelpKey(msg tea.KeyMsg) Model {
	if limit := m.helpScrollMax(); limit > 0 {
		switch msg.String() {
		case "j", "J", "down":
			m.helpScroll = min(m.helpScroll+1, limit)
			return m
		case "k", "K", "up":
			m.helpScroll = max(m.helpScroll-1, 0)
			return m
		}
	}
	m.showHelp = false
	return m
}

func (m Model) renderHelp() string {
	lines := helpLines()
	hint := "  Press any key to close"
	if limit := m.helpScrollMax(); limit > 0 {
		hint = "  [j/k] scroll  any other key closes"
		start := min(m.helpScroll, limit)
		visible := lines[start : start+m.helpVisibleRows()]
		// Keep the box from changing width while scrolling.
		width := lipgloss.Width(strings.Join(lines, "\n"))
		lines = append([]string(nil), visible...)
		lines[0] += strings.Repeat(" ", width-lipgloss.Width(lines[0]))
	}
	text := strings.Join(lines, "\n") + "\n\n" + keyDescStyle.Render(hint)
	content := helpOverlayStyle.Render(text)

	// Center in terminal
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}
