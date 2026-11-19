package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) contextMenuActions() []string {
	switch m.activeTab {
	case TabContainers:
		if r, _ := m.selectedRow(); r.header {
			return []string{"  Start All", "  Stop All", "  Restart All", "  Kill All", "  Remove All"}
		}
		return []string{"  Open Shell", "  Open Shell Here", "  Follow Logs", "  Start", "  Stop", "  Restart", "  Kill", "  Remove"}
	case TabImages:
		return []string{"  Remove Image"}
	case TabVolumes:
		return []string{"  Remove Volume"}
	case TabNetworks:
		return []string{"  Remove Network"}
	}
	return nil
}

func (m Model) renderWithContextMenu(header, tabBar, body, footer string) string {
	actions := m.contextMenuActions()

	var menuLines []string
	for i, a := range actions {
		if i == m.contextMenuIdx {
			menuLines = append(menuLines, contextMenuSelectedStyle.Render("▶ "+a))
		} else {
			menuLines = append(menuLines, contextMenuItemStyle.Render("  "+a))
		}
	}

	menuContent := panelTitleStyle.Render("Actions") + "\n" +
		dividerStyle.Render(strings.Repeat("─", 24)) + "\n" +
		strings.Join(menuLines, "\n") + "\n\n" +
		keyDescStyle.Render("[esc] close")

	menu := contextMenuStyle.Render(menuContent)
	if lipgloss.Height(menu) > lipgloss.Height(body) {
		menu = contextMenuStyle.Render(strings.Join(menuLines, "\n")) // short terminal: just the actions
	}

	// Show the menu centered in the body area. (Slicing the rendered body
	// string would cut through ANSI escapes and multi-byte runes.)
	bodyWithMenu := lipgloss.Place(m.width, lipgloss.Height(body), lipgloss.Center, lipgloss.Center, menu)

	return lipgloss.JoinVertical(lipgloss.Left,
		header,
		tabBar,
		bodyWithMenu,
		footer,
	)
}
