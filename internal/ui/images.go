package ui

import (
	"fmt"
	"strings"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderImageList(w, h int) []string {
	var lines []string
	availW := w - 4 // style padding (L/R) + list marker prefix
	if availW < 10 {
		availW = 10
	}
	if len(m.images) == 0 {
		return []string{listItemStyle.Render("  no images found")}
	}
	for i, img := range m.images {
		if i < m.listScrollOffset {
			continue
		}
		if len(lines) >= h {
			break
		}
		size := formatBytes(img.Size)
		sizeW := lipgloss.Width(size)
		nameWidth := availW - sizeW - 1 // one space between name and size
		if nameWidth < 1 {
			nameWidth = 1
		}
		name := truncate(fmt.Sprintf("%s:%s", img.Name, img.Tag), nameWidth)
		sizeStr := lipgloss.NewStyle().Foreground(colorGray).Render(size)
		gap := availW - lipgloss.Width(name) - sizeW
		if gap < 1 {
			gap = 1
		}
		line := name + strings.Repeat(" ", gap) + sizeStr
		if i == m.selectedIndex {
			lines = append(lines, selectedItemStyle.Render("▶ "+line))
		} else {
			lines = append(lines, listItemStyle.Render("  "+line))
		}
	}
	return lines
}

func (m Model) renderImageDetail(w, h int) string {
	if len(m.images) == 0 {
		return ""
	}
	img := m.images[m.selectedIndex]

	var sb strings.Builder
	sb.WriteString(panelTitleStyle.Render(fmt.Sprintf("%s:%s", img.Name, img.Tag)) + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n\n")

	sb.WriteString(detailSectionStyle.Render("  IMAGE INFO") + "\n")
	rows := [][]string{
		{"ID", img.ID},
		{"Name", img.Name},
		{"Tag", img.Tag},
		{"Size", formatBytes(img.Size)},
		{"Created", timeAgo(img.Created)},
	}
	for _, row := range rows {
		key := detailKeyStyle.Render(row[0])
		val := detailValStyle.Render(row[1])
		sb.WriteString(fmt.Sprintf("  %s  %s\n", key, val))
	}

	sb.WriteString("\n" + detailSectionStyle.Render("  LAYERS (HISTORY)") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n")
	layers, loaded := m.imageHistory[img.ID]
	switch {
	case !loaded || layers == nil:
		layers = []docker.Layer{{CreatedBy: "loading..."}}
	case len(layers) == 0:
		layers = []docker.Layer{{CreatedBy: "(no history)"}}
	}

	// Show only the layers that fit, starting at the J/K scroll offset.
	visible := h - strings.Count(sb.String(), "\n") - 2 // 2 lines for the hint
	if visible < 1 {
		visible = 1
	}
	start := m.detailScrollOffset
	if start > len(layers)-1 {
		start = len(layers) - 1
	}
	end := start + visible
	if end > len(layers) {
		end = len(layers)
	}
	for _, l := range layers[start:end] {
		line := l.CreatedBy
		if l.Size > 0 {
			line = fmt.Sprintf("%s  (%s)", line, formatBytes(l.Size))
		}
		sb.WriteString(logTextStyle.Render("  "+truncate(line, w-4)) + "\n")
	}

	hint := "  [enter] actions"
	if len(layers) > visible {
		hint += fmt.Sprintf("  [J/K] scroll layers (%d-%d of %d)", start+1, end, len(layers))
	}
	sb.WriteString("\n" + keyDescStyle.Render(hint))
	return sb.String()
}
