package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Below this size the panels have no room for content.
const minWidth, minHeight = 40, 12

func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}
	view := "Terminal too small"
	if m.width >= minWidth && m.height >= minHeight {
		view = m.renderView()
	}
	// A line too many would push the header off screen.
	return fitBox(view, m.width, m.height)
}

func (m Model) renderView() string {
	if m.showLogo {
		return m.renderWelcomePage()
	}

	if m.showHelp {
		return m.renderHelp()
	}

	header := m.renderHeader()
	tabBar := m.renderTabBar()
	body := m.renderBody()
	footer := m.renderFooter()

	view := lipgloss.JoinVertical(lipgloss.Left,
		header,
		tabBar,
		body,
		footer,
	)

	if m.showContextMenu {
		return m.renderWithContextMenu(header, tabBar, body, footer)
	}

	return view
}

func (m Model) renderHeader() string {
	title := logoStyle.Render("  DOCKLENS")
	ver := m.version
	if ver != "dev" {
		ver = "v" + strings.TrimPrefix(ver, "v")
	}
	version := lipgloss.NewStyle().Foreground(colorGray).Render(ver)
	left := lipgloss.JoinHorizontal(lipgloss.Center, title, "  ", version)

	host := "not connected"
	if m.cli != nil {
		host = m.cli.DaemonHost()
	}
	maxRight := m.width - lipgloss.Width(left) - 8
	var right string
	switch {
	case m.lastErr != "":
		right = lipgloss.NewStyle().Foreground(colorRed).Render(truncate("✖ "+sanitizeLine(m.lastErr), maxRight))
	case m.statusMsg != "":
		right = lipgloss.NewStyle().Foreground(colorYellow).Render(truncate(sanitizeLine(m.statusMsg), maxRight))
	default:
		right = lipgloss.NewStyle().Foreground(colorDimCyan).Render(truncate("⬡ "+host, maxRight))
	}

	padding := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	if padding < 0 {
		padding = 0
	}

	return headerStyle.Width(m.width).Render(
		left + strings.Repeat(" ", padding) + right,
	)
}

func (m Model) renderTabBar() string {
	var tabs []string

	for i := Tab(0); i < tabCount; i++ {
		label := tabNames[i]
		if i == m.activeTab {
			tabs = append(tabs, activeTabStyle.Render(label))
		} else {
			tabs = append(tabs, inactiveTabStyle.Render(label))
		}
	}

	bar := lipgloss.JoinHorizontal(lipgloss.Bottom, tabs...)
	// Clip rather than wrap when the terminal is too narrow for every tab.
	return tabBarStyle.Width(m.width).Render(fitBox(bar, m.width-1, lipgloss.Height(bar)))
}

func (m Model) renderBody() string {
	bodyHeight := m.height - 7 // header + tabbar + footer + some padding

	leftWidth := m.width * 30 / 100
	rightWidth := m.width - leftWidth - 5 // both panels' side borders and the gap

	// Clip content to the panel so a long list or detail view can never grow
	// the body past the terminal and push the header and tabs off screen.
	leftContent := fitBox(m.renderLeftPanel(leftWidth-4, bodyHeight-2), leftWidth, bodyHeight)
	rightContent := fitBox(m.renderRightPanel(rightWidth-4, bodyHeight-2), rightWidth, bodyHeight)

	left := leftPanelStyle.
		Width(leftWidth).
		Height(bodyHeight).
		Render(leftContent)

	right := rightPanelStyle.
		Width(rightWidth).
		Height(bodyHeight).
		Render(rightContent)

	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) renderLeftPanel(w, h int) string {
	var lines []string

	titleText := tabNames[m.activeTab]
	if m.activeTab == TabContainers {
		up := 0
		for _, c := range m.containers {
			if c.Status.IsUp() {
				up++
			}
		}
		count := fmt.Sprintf("  %d up · %d down", up, len(m.containers)-up)
		if lipgloss.Width(titleText+count) > w {
			count = fmt.Sprintf("  %d/%d", up, len(m.containers))
		}
		titleText += lipgloss.NewStyle().Foreground(colorGray).Bold(false).Render(count)
	}
	title := panelTitleStyle.Render(titleText)
	lines = append(lines, title)
	lines = append(lines, dividerStyle.Render(strings.Repeat("─", w)))

	switch m.activeTab {
	case TabContainers:
		lines = append(lines, m.renderContainerList(w, h-3)...)
	case TabImages:
		lines = append(lines, m.renderImageList(w, h-3)...)
	case TabVolumes:
		lines = append(lines, m.renderVolumeList(w, h-3)...)
	case TabNetworks:
		lines = append(lines, m.renderNetworkList(w, h-3)...)
	case TabSystem:
		lines = append(lines, m.renderSystemList(w, h-3)...)
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderRightPanel(w, h int) string {
	switch m.activeTab {
	case TabContainers:
		return m.renderContainerDetail(w, h)
	case TabImages:
		return m.renderImageDetail(w, h)
	case TabVolumes:
		return m.renderVolumeDetail(w, h)
	case TabNetworks:
		return m.renderNetworkDetail(w, h)
	case TabSystem:
		return m.renderSystemDetail(w, h)
	}
	return ""
}

func (m Model) renderFooter() string {
	keys := []struct{ key, desc string }{
		{"tab", "switch tab"},
		{"j/k", "navigate"},
		{"enter", "actions"},
		{"?", "help"},
		{"q", "quit"},
	}
	if m.activeTab == TabContainers {
		keys = append(keys[:2], append([]struct{ key, desc string }{{"s", "up/down"}}, keys[2:]...)...)
	}

	var parts []string
	for _, k := range keys {
		parts = append(parts, keyStyle.Render(" "+k.key+" ")+keyDescStyle.Render(" "+k.desc))
	}

	content := strings.Join(parts, "  ")
	if m.confirm != nil {
		content = "" // filled in below, once the available width is known
	}
	right := lipgloss.NewStyle().Foreground(colorGray).Render(fmt.Sprintf("[%d/%d]",
		m.selectedIndex+1, m.currentListLen()))

	// Keep the footer on one line on narrow terminals (4 = horizontal padding).
	maxContent := m.width - lipgloss.Width(right) - 5
	if m.confirm != nil {
		// Shorten the question, never the keys that answer it.
		hint := "  " + keyStyle.Render(" y ") + keyDescStyle.Render(" confirm  any other key cancels")
		if m.width < 100 {
			hint = "  " + keyStyle.Render(" y ") + keyDescStyle.Render(" yes  other keys: no")
		}
		content = lipgloss.NewStyle().Foreground(colorRed).Bold(true).
			Render(truncate("⚠ "+m.confirm.prompt, maxContent-lipgloss.Width(hint))) + hint
	}
	if lipgloss.Width(content) > maxContent {
		content = ansi.Truncate(content, max(maxContent, 0), "…")
	}
	pad := m.width - lipgloss.Width(content) - lipgloss.Width(right) - 4
	if pad < 0 {
		pad = 0
	}

	return footerStyle.Width(m.width).Render(
		content + strings.Repeat(" ", pad) + right,
	)
}
