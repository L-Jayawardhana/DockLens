package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderSystemList(w, h int) []string {
	items := []string{"  Daemon Info", "  Disk Usage (df)", "  System Prune"}
	var lines []string
	for i, item := range items {
		if i == m.selectedIndex {
			lines = append(lines, selectedItemStyle.Width(w).Render("▶ "+strings.TrimSpace(item)))
		} else {
			lines = append(lines, listItemStyle.Width(w).Render(item))
		}
	}
	_ = h
	return lines
}

func (m Model) renderSystemDetail(w, h int) string {
	switch m.selectedIndex {
	case 1:
		return m.renderSystemDiskUsage(w, h)
	case 2:
		return m.renderSystemPrune(w, h)
	default:
		return m.renderSystemDashboard(w, h)
	}
}

func (m Model) renderSystemDashboard(w, h int) string {
	s, du := m.systemInfo, m.diskUsage
	var sb strings.Builder

	sb.WriteString(panelTitleStyle.Render("  System Overview") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	// Stat cards row
	cards := []struct{ label, value string }{
		{"CONTAINERS", fmt.Sprintf("%d / %d up", s.ContainersUp, s.Containers)},
		{"IMAGES", fmt.Sprintf("%d total", s.Images)},
		{"DISK USED", m.diskSize(du.Total())},
		{"RECLAIMABLE", m.diskSize(du.Reclaimable)},
	}

	// Four cards in a row, or two rows of two when the panel is narrow. Each
	// card's border adds 2 columns.
	var cardParts []string
	perRow := len(cards)
	if w/perRow-2 < 14 {
		perRow = 2
	}
	cardW := max(w/perRow-2, 12)
	cardStyle := dashboardBoxStyle.Padding(0, 0)
	for _, c := range cards {
		box := cardStyle.Width(cardW).Render(
			lipgloss.NewStyle().Foreground(colorGray).Render(c.label) + "\n" +
				metricValueGreenStyle.Render(c.value),
		)
		cardParts = append(cardParts, box)
	}
	for i := 0; i < len(cardParts); i += perRow {
		sb.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, cardParts[i:i+perRow]...) + "\n")
	}
	sb.WriteString("\n")

	// Daemon info
	sb.WriteString(detailSectionStyle.Render("  DAEMON INFO") + "\n")
	rows := [][]string{
		{"Docker Version", s.DockerVersion},
		{"API Version", s.APIVersion},
		{"OS / Arch", fmt.Sprintf("%s / %s", s.OS, s.Arch)},
		{"Kernel", s.Kernel},
		{"CPUs", fmt.Sprintf("%d", s.CPUs)},
		{"Total Memory", fmt.Sprintf("%.2f GiB", float64(s.TotalMemory)/1024/1024/1024)},
		{"Storage Driver", s.StorageDriver},
	}
	for _, row := range rows {
		key := detailKeyStyle.Render(row[0])
		val := detailValStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	// Disk usage
	sb.WriteString("\n" + detailSectionStyle.Render("  DISK USAGE") + "\n")
	diskRows := [][]string{
		{"Images", m.diskSize(du.Images)},
		{"Volumes", m.diskSize(du.Volumes)},
		{"Build Cache", m.diskSize(du.BuildCache)},
		{"Total Used", m.diskSize(du.Total())},
	}
	for _, row := range diskRows {
		key := detailKeyStyle.Render(row[0])
		val := metricValueStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	// Prune warning
	sb.WriteString("\n")
	pruneBtn := lipgloss.NewStyle().
		Foreground(colorRed).
		Bold(true).
		Border(lipgloss.RoundedBorder(), true).
		BorderForeground(colorRed).
		Padding(0, 2).
		Render("  System Prune  [p]  — cleans up unused data")
	sb.WriteString(pruneBtn)
	if m.statusMsg != "" {
		sb.WriteString("\n\n" + keyDescStyle.Render("  "+sanitizeLine(m.statusMsg)))
	}

	_ = h
	return sb.String()
}

func (m Model) renderSystemDiskUsage(w, h int) string {
	s, du := m.systemInfo, m.diskUsage
	var sb strings.Builder

	sb.WriteString(panelTitleStyle.Render("  Docker Disk Usage (system df)") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	rows := [][]string{
		{"Disk Total", s.DiskTotal},
		{"Disk Used", m.diskSize(du.Total())},
		{"Images", m.diskSize(du.Images)},
		{"Volumes", m.diskSize(du.Volumes)},
		{"Build Cache", m.diskSize(du.BuildCache)},
		{"Reclaimable", m.diskSize(du.Reclaimable)},
	}

	for _, row := range rows {
		key := detailKeyStyle.Render(row[0])
		val := metricValueStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	sb.WriteString("\n" + keyDescStyle.Render("  Refreshes every 30s"))
	if m.statusMsg != "" {
		sb.WriteString("\n" + keyDescStyle.Render("  "+sanitizeLine(m.statusMsg)))
	}

	_ = h
	return sb.String()
}

// diskSize formats a disk usage figure, or a placeholder until the first
// disk usage report has arrived.
func (m Model) diskSize(b int64) string {
	if m.diskUsage.VolumeSizes == nil {
		return "…"
	}
	return formatBytes(b)
}

func (m Model) renderSystemPrune(w, h int) string {
	var sb strings.Builder

	sb.WriteString(panelTitleStyle.Render("  System Prune") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	warning := lipgloss.NewStyle().
		Foreground(colorRed).
		Bold(true).
		Render("  This permanently removes:")
	sb.WriteString(warning + "\n\n")
	for _, item := range []string{
		"all stopped containers",
		"untagged (dangling) images",
		"anonymous volumes no container uses",
		"networks no container uses",
		"the whole build cache",
	} {
		sb.WriteString(detailValStyle.Render("  • "+item) + "\n")
	}
	sb.WriteString("\n" + keyDescStyle.Render("  Tagged images and named volumes are kept.") + "\n\n")

	btn := lipgloss.NewStyle().
		Foreground(colorBg).
		Background(colorRed).
		Bold(true).
		Padding(0, 2).
		Render("  Press [enter] or [p] to run prune  ")
	sb.WriteString(btn)

	if m.statusMsg != "" {
		sb.WriteString("\n\n" + keyDescStyle.Render("  "+sanitizeLine(m.statusMsg)))
	}

	_ = h
	return sb.String()
}
