package ui

import (
	"fmt"
	"strings"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderVolumeList(w, h int) []string {
	var lines []string
	availW := w - 4 // style padding (L/R) + list marker prefix
	if availW < 10 {
		availW = 10
	}
	if len(m.volumes) == 0 {
		return []string{listItemStyle.Render("  no volumes found")}
	}
	for i, v := range m.volumes {
		if i < m.listScrollOffset {
			continue
		}
		if len(lines) >= h {
			break
		}
		prefix := "  "
		if v.Orphaned {
			prefix = lipgloss.NewStyle().Foreground(colorYellow).Render("⚠ ")
		}

		sizeRaw := volumeSize(v)
		sizeStr := lipgloss.NewStyle().Foreground(colorGray).Render(sizeRaw)
		sizeW := lipgloss.Width(sizeRaw)
		prefixW := lipgloss.Width(prefix)
		nameWidth := availW - prefixW - sizeW - 1
		if nameWidth < 1 {
			nameWidth = 1
		}
		name := truncate(v.Name, nameWidth)
		gap := availW - prefixW - lipgloss.Width(name) - sizeW
		if gap < 1 {
			gap = 1
		}
		line := prefix + name + strings.Repeat(" ", gap) + sizeStr
		if i == m.selectedIndex {
			lines = append(lines, selectedItemStyle.Render("▶ "+line))
		} else {
			lines = append(lines, listItemStyle.Render("  "+line))
		}
	}
	return lines
}

func (m Model) renderVolumeDetail(w, h int) string {
	if len(m.volumes) == 0 {
		return ""
	}
	v := m.volumes[m.selectedIndex]

	var sb strings.Builder
	sb.WriteString(panelTitleStyle.Render(v.Name) + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	if v.Orphaned {
		warning := lipgloss.NewStyle().
			Foreground(colorYellow).
			Bold(true).
			Border(lipgloss.RoundedBorder(), true).
			BorderForeground(colorYellow).
			Padding(0, 1).
			Render("⚠  ORPHANED VOLUME — No container is using this volume.\n     Consider removing it to free disk space.")
		sb.WriteString(warning + "\n\n")
	}

	sb.WriteString(detailSectionStyle.Render("  VOLUME INFO") + "\n")
	rows := [][]string{
		{"Driver", v.Driver},
		{"Size", volumeSize(v)},
		{"Created", timeAgo(v.Created)},
		{"Mount Point", truncate(v.MountPoint, w-22)},
	}
	for _, row := range rows {
		key := detailKeyStyle.Render(row[0])
		val := detailValStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	sb.WriteString("\n" + keyDescStyle.Render("  [enter] actions"))
	_ = h
	return sb.String()
}

func volumeSize(v docker.Volume) string {
	if v.Size < 0 {
		return "N/A"
	}
	return formatBytes(v.Size)
}
