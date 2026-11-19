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
	s := m.systemInfo
	var sb strings.Builder

	sb.WriteString(panelTitleStyle.Render("  System Overview") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	// Stat cards row
	cards := []struct{ label, value string }{
		{"CONTAINERS", fmt.Sprintf("%d / %d up", s.ContainersUp, s.Containers)},
		{"IMAGES", fmt.Sprintf("%d total", s.Images)},
		{"DISK USED", formatBytes(s.DiskUsed)},
		{"RECLAIMABLE", formatBytes(s.Reclaimable)},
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
		{"Images", formatBytes(s.ImagesSize)},
		{"Volumes", formatBytes(s.VolumesSize)},
		{"Build Cache", formatBytes(s.BuildCacheSize)},
		{"Total Used", formatBytes(s.DiskUsed)},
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
		Render("  System Prune  [p]  — removes all unused data")
	sb.WriteString(pruneBtn)
	if m.statusMsg != "" {
		sb.WriteString("\n\n" + keyDescStyle.Render("  "+sanitizeLine(m.statusMsg)))
	}

	_ = h
	return sb.String()
}

func (m Model) renderSystemDiskUsage(w, h int) string {
	s := m.systemInfo
	var sb strings.Builder

	sb.WriteString(panelTitleStyle.Render("  Docker Disk Usage (system df)") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	rows := [][]string{
		{"Disk Total", s.DiskTotal},
		{"Disk Used", formatBytes(s.DiskUsed)},
		{"Images", formatBytes(s.ImagesSize)},
		{"Volumes", formatBytes(s.VolumesSize)},
		{"Build Cache", formatBytes(s.BuildCacheSize)},
		{"Reclaimable", formatBytes(s.Reclaimable)},
	}

	for _, row := range rows {
		key := detailKeyStyle.Render(row[0])
		val := metricValueStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	sb.WriteString("\n" + keyDescStyle.Render("  Auto-refresh every 3s"))
	if m.statusMsg != "" {
		sb.WriteString("\n" + keyDescStyle.Render("  "+sanitizeLine(m.statusMsg)))
	}

	_ = h
	return sb.String()
}

func (m Model) renderSystemPrune(w, h int) string {
	var sb strings.Builder

	sb.WriteString(panelTitleStyle.Render("  System Prune") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	warning := lipgloss.NewStyle().
		Foreground(colorRed).
		Bold(true).
		Render("  This removes ALL unused containers, images, volumes, networks, and build cache.")
	sb.WriteString(warning + "\n\n")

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
