package ui

import (
	"fmt"
	"strings"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderContainerList(w, h int) []string {
	var lines []string
	if len(m.containers) == 0 {
		lines = append(lines, listItemStyle.Width(w).Render("  no containers"))
		return lines
	}
	indent := ""
	if m.grouped() {
		indent = "  "
	}
	for i, r := range m.containerRows() {
		if i < m.listScrollOffset {
			continue
		}
		if len(lines) >= h {
			break
		}
		if r.header {
			lines = append(lines, m.renderGroupHeader(r, w, i == m.selectedIndex))
			continue
		}
		c := m.containers[r.idx]

		statusDot := statusDot(c.Status)
		if _, busy := m.pending[c.ID]; busy {
			statusDot = statusPausedStyle.Render("◌")
		}
		// listItemStyle padding (2) + "▶ " marker (2) + dot and space (2)
		name := truncate(displayName(c), w-6-len(indent))
		if !c.Status.IsUp() && i != m.selectedIndex {
			name = lipgloss.NewStyle().Foreground(colorLightGray).Render(name)
		}
		line := indent + statusDot + " " + name

		if i == m.selectedIndex {
			lines = append(lines, selectedItemStyle.Width(w).Render("▶ "+line))
		} else {
			lines = append(lines, listItemStyle.Width(w).Render("  "+line))
		}
	}
	return lines
}

func (m Model) renderContainerDetail(w, h int) string {
	if len(m.containers) == 0 {
		return "  no containers found"
	}

	r, ok := m.selectedRow()
	if !ok {
		return ""
	}
	if r.header {
		return m.renderGroupDetail(r.group, w, h)
	}
	var sb strings.Builder
	c := m.containers[r.idx]

	// On short terminals (such as the usual default of 80x24), drop the
	// spacing and secondary details so that some log lines stay visible.
	compact := h < 26
	section, gap := detailSectionStyle, "\n"
	if compact {
		section, gap = section.MarginTop(0), ""
	}

	// Selected container details
	badge := renderStatusBadge(c.Status)
	pendingLabel, busy := m.pending[c.ID]
	if busy {
		badge = lipgloss.NewStyle().Foreground(colorBg).Background(colorYellow).
			Bold(true).Padding(0, 1).Render("◌ " + strings.ToUpper(pendingLabel) + "…")
	}
	title := c.Name
	if !compact {
		title = "DETAILED INFO: " + title
	}
	sb.WriteString(section.Render("  "+title) + "  " + badge + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n")

	// Actions bar: the main way to bring this container up or down.
	sb.WriteString(m.renderContainerActions(c, busy, w) + "\n" + gap)

	// Stats row
	if c.Status == docker.StatusRunning {
		cpuBar := renderProgressBar(c.CPU, 100, 20)
		memPct := 0.0
		if c.MemMax > 0 {
			memPct = c.Memory / c.MemMax * 100
		}
		memBar := renderProgressBar(memPct, 100, 20)

		sb.WriteString(fmt.Sprintf("  %s CPU   %s  %.1f%%\n",
			metricLabelStyle.Render(""), cpuBar, c.CPU))
		sb.WriteString(fmt.Sprintf("  %s MEM   %s  %.1f / %.0f MiB\n"+gap,
			metricLabelStyle.Render(""), memBar, c.Memory, c.MemMax))
	} else {
		sb.WriteString(lipgloss.NewStyle().Foreground(colorGray).
			Render("  Not running — no live CPU / memory stats.") + "\n" + gap + gap)
	}

	// Info table
	rows := [][]string{
		{"ID", c.ID},
		{"Project", c.Project},
		{"Image", c.Image},
		{"Ports", c.Ports},
		{"Network", c.Network},
		{"Created", timeAgo(c.Created)},
	}
	for _, row := range rows {
		if row[1] == "" && row[0] == "Project" {
			continue
		}
		if compact && row[0] != "Image" && row[0] != "Ports" {
			continue
		}
		key := detailKeyStyle.Render(row[0])
		val := detailValStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	// Logs
	sb.WriteString(gap + section.Render("  LOGS") + "  " + m.renderLogState(c) + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n")

	usedLines := strings.Count(sb.String(), "\n")
	totalVisibleLogs := h - usedLines - 3 // blank line, divider and hints at the bottom
	if compact {
		totalVisibleLogs = h - usedLines - 1 // hints only
	}
	if totalVisibleLogs < 0 {
		totalVisibleLogs = 0
	}

	// Window ending logScrollback lines above the newest line.
	end := len(m.logLines) - m.logScrollback
	start := max(end-totalVisibleLogs, 0)
	logsToShow := m.logLines[start:end]
	if len(m.logLines) == 0 && totalVisibleLogs > 0 {
		sb.WriteString(keyDescStyle.Render("  (no log output yet)") + "\n")
		totalVisibleLogs--
	}

	for _, log := range logsToShow {
		ts := logTimestampStyle.Render(log.Timestamp)
		text := logTextStyle.Render(truncate(log.Text, w-22))
		sb.WriteString(fmt.Sprintf("  %s  %s\n", ts, text))
	}

	for i := 0; i < totalVisibleLogs-len(logsToShow); i++ {
		sb.WriteString("\n")
	}

	// Key hints
	if !compact {
		sb.WriteString("\n" + dividerStyle.Render(strings.Repeat("─", w)) + "\n")
	}
	follow := "[f] pause"
	if m.logPaused {
		follow = "[f] follow"
	}
	hint := "  [enter] more actions  [J/K] scroll logs  " + follow
	if lipgloss.Width(hint) > w {
		hint = "  [enter] actions  [J/K] scroll  " + follow
	}
	sb.WriteString(keyDescStyle.Render(hint))

	return sb.String()
}

// renderLogState is the badge next to the LOGS heading.
func (m Model) renderLogState(c docker.Container) string {
	s := m.logStream
	switch {
	case s == nil || s.id != c.ID:
		return keyDescStyle.Render("connecting…")
	case s.ended && s.err != nil:
		return lipgloss.NewStyle().Foreground(colorRed).Render("■ stream error: " + s.err.Error())
	case s.ended && c.Status == docker.StatusRunning && !m.logPaused:
		return keyDescStyle.Render("reconnecting…")
	case s.ended && c.Status == docker.StatusRunning:
		return lipgloss.NewStyle().Foreground(colorYellow).Render("❚❚ PAUSED · stream ended, [f] reconnects")
	case s.ended:
		return lipgloss.NewStyle().Foreground(colorGray).Render("■ ended — container not running")
	case m.logPaused:
		label := "❚❚ PAUSED"
		if m.logScrollback > 0 {
			label += fmt.Sprintf(" · %d newer lines below", m.logScrollback)
		}
		return lipgloss.NewStyle().Foreground(colorYellow).Bold(true).Render(label)
	}
	return statusRunningStyle.Render("● LIVE")
}

// renderContainerActions draws the ACTIONS bar for the selected container,
// showing Start or Stop depending on its state, plus a SHELL row when running.
func (m Model) renderContainerActions(c docker.Container, busy bool, w int) string {
	if busy {
		return "  " + lipgloss.NewStyle().Foreground(colorYellow).Render("Working… actions are disabled until Docker responds.")
	}
	rows := []actionRow{{title: "ACTIONS"}}
	if c.Status.IsUp() {
		rows[0].btns = []actionBtn{{"s", "Stop (down)", "Stop", colorRed}, {"r", "Restart", "Restart", colorYellow}}
	} else {
		rows[0].btns = []actionBtn{{"s", "Start (up)", "Start", colorGreen}, {"d", "Remove", "Remove", colorRed}}
	}
	// Shell options get their own row so both are visible with their meaning.
	if c.Status == docker.StatusRunning {
		rows = append(rows, actionRow{title: "SHELL", btns: []actionBtn{
			{"e", "New window", "Window", colorCyan},
			{"E", "This terminal", "Here", colorCyan},
		}})
	}
	return renderActionGrid(rows, w)
}

// actionBtn is one key in an actions bar, with a shorter label for narrow panels.
type actionBtn struct {
	key, label, short string
	color             lipgloss.TerminalColor
}

// actionRow is a titled row of buttons, e.g. ACTIONS or SHELL.
type actionRow struct {
	title string
	btns  []actionBtn
}

// renderActionGrid lays out rows of buttons as a grid: titles share one
// column and the n-th button of every row starts at the same position. If
// the full labels don't fit in w, it falls back to short labels, then drops
// the titles, so every key stays visible.
func renderActionGrid(rows []actionRow, w int) string {
	layout := func(short, withTitle bool, gap int) []string {
		label := func(b actionBtn) string {
			if short {
				return b.short
			}
			return b.label
		}
		// width of each button column across all rows
		var colW []int
		for _, r := range rows {
			for i, b := range r.btns {
				bw := lipgloss.Width(actionButton(b.key, label(b), b.color))
				if i >= len(colW) {
					colW = append(colW, bw)
				} else {
					colW[i] = max(colW[i], bw)
				}
			}
		}
		lines := make([]string, len(rows))
		for ri, r := range rows {
			line := "  "
			if withTitle {
				line += detailKeyStyle.Render(r.title) + "  "
			}
			for i, b := range r.btns {
				btn := actionButton(b.key, label(b), b.color)
				if i < len(r.btns)-1 {
					btn += strings.Repeat(" ", colW[i]-lipgloss.Width(btn)+gap)
				}
				line += btn
			}
			lines[ri] = line
		}
		return lines
	}
	fits := func(lines []string) bool {
		for _, l := range lines {
			if lipgloss.Width(l) > w {
				return false
			}
		}
		return true
	}
	for _, try := range []struct {
		short, withTitle bool
		gap              int
	}{{false, true, 3}, {true, true, 2}, {true, false, 2}} {
		if lines := layout(try.short, try.withTitle, try.gap); fits(lines) {
			return strings.Join(lines, "\n")
		}
	}
	return strings.Join(layout(true, false, 1), "\n")
}

// actionButton renders a key badge followed by its label, e.g. [s] Stop.
func actionButton(key, label string, color lipgloss.TerminalColor) string {
	return lipgloss.NewStyle().Foreground(colorBg).Background(color).Bold(true).Render(" "+key+" ") +
		lipgloss.NewStyle().Foreground(color).Bold(true).Render(" "+label)
}

func statusDot(s docker.ContainerStatus) string {
	switch s {
	case docker.StatusRunning:
		return statusRunningStyle.Render("●")
	case docker.StatusStopped:
		return statusStoppedStyle.Render("●")
	case docker.StatusPaused:
		return statusPausedStyle.Render("●")
	default:
		return lipgloss.NewStyle().Foreground(colorGray).Render("●")
	}
}

func renderStatusBadge(s docker.ContainerStatus) string {
	switch s {
	case docker.StatusRunning:
		return lipgloss.NewStyle().
			Foreground(colorBg).Background(colorGreen).
			Bold(true).Padding(0, 1).Render("  RUNNING")
	case docker.StatusStopped:
		return lipgloss.NewStyle().
			Foreground(colorBg).Background(colorRed).
			Bold(true).Padding(0, 1).Render("  STOPPED")
	case docker.StatusPaused:
		return lipgloss.NewStyle().
			Foreground(colorBg).Background(colorYellow).
			Bold(true).Padding(0, 1).Render("  PAUSED")
	default:
		return lipgloss.NewStyle().
			Foreground(colorBg).Background(colorGray).
			Bold(true).Padding(0, 1).Render(string(s))
	}
}

func renderProgressBar(val, max float64, width int) string {
	if max == 0 {
		max = 1
	}
	filled := int(val / max * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	empty := width - filled

	color := colorGreen
	if val/max > 0.7 {
		color = colorYellow
	}
	if val/max > 0.9 {
		color = colorRed
	}

	bar := lipgloss.NewStyle().Background(color).Render(strings.Repeat(" ", filled))
	bar += lipgloss.NewStyle().Background(colorBorder).Render(strings.Repeat(" ", empty))
	return "[" + bar + "]"
}
