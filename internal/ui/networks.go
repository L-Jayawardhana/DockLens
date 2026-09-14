package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderNetworkList(w, h int) []string {
	var lines []string
	availW := w - 4 // style padding (L/R) + list marker prefix
	if availW < 10 {
		availW = 10
	}
	if len(m.networks) == 0 {
		return []string{listItemStyle.Render("  no networks found")}
	}
	for i, n := range m.networks {
		if i < m.listScrollOffset {
			continue
		}
		if len(lines) >= h {
			break
		}
		driverRaw := n.Driver
		driver := lipgloss.NewStyle().Foreground(colorGray).Render(driverRaw)
		driverW := lipgloss.Width(driverRaw)
		nameWidth := availW - driverW - 1
		if nameWidth < 1 {
			nameWidth = 1
		}
		name := truncate(n.Name, nameWidth)
		gap := availW - lipgloss.Width(name) - driverW
		if gap < 1 {
			gap = 1
		}
		line := name + strings.Repeat(" ", gap) + driver
		if i == m.selectedIndex {
			lines = append(lines, selectedItemStyle.Render("▶ "+line))
		} else {
			lines = append(lines, listItemStyle.Render("  "+line))
		}
	}
	return lines
}

func (m Model) renderNetworkDetail(w, h int) string {
	if len(m.networks) == 0 {
		return ""
	}
	n := m.networks[m.selectedIndex]

	var sb strings.Builder
	sb.WriteString(panelTitleStyle.Render(n.Name) + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	sb.WriteString(detailSectionStyle.Render("  NETWORK INFO") + "\n")
	rows := [][]string{
		{"ID", n.ID},
		{"Driver", n.Driver},
		{"Scope", n.Scope},
		{"Subnet", n.Subnet},
	}
	for _, row := range rows {
		key := detailKeyStyle.Render(row[0])
		val := detailValStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	sb.WriteString("\n" + detailSectionStyle.Render("  CONNECTED CONTAINERS") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n")
	if len(n.Containers) == 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(colorGray).Render("  (none)") + "\n")
	} else {
		for _, cn := range n.Containers {
			sb.WriteString(lipgloss.NewStyle().Foreground(colorGreen).Render("  ● ") +
				detailValStyle.Render(cn) + "\n")
		}
	}

	sb.WriteString("\n" + keyDescStyle.Render("  [enter] actions"))
	_ = h
	return sb.String()
}
