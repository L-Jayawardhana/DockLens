package ui

import (
	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderWelcomePage() string {
	logoStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#00f0f9")).
		Padding(1, 2)

	desc := lipgloss.NewStyle().
		Foreground(colorLightGray).
		Render("DockLens is a fast terminal dashboard for Docker.\nMonitor containers, images, volumes, networks, and system usage in real time.")

	hint := lipgloss.NewStyle().
		Foreground(colorCyan).
		Bold(true).
		Render("Press Enter to continue")

	quitHint := keyDescStyle.Render("Press q to quit")

	content := lipgloss.JoinVertical(
		lipgloss.Center,
		logoStyle.Render(logo),
		"",
		desc,
		"",
		hint,
		quitHint,
	)

	creditsStyle := lipgloss.NewStyle().
		Foreground(colorGray).
		Align(lipgloss.Center)

	creditsLine := lipgloss.JoinHorizontal(
		lipgloss.Left,
		"Developer: Lakdinu Jayawardhana",
		"   •   ",
		"GitHub: L-Jayawardhana",
		"   •   ",
		"Email: lakdinurameshjayawardhana@gmail.com",
	)

	credits := creditsStyle.Width(m.width).Render(
		creditsLine,
	)

	welcomeHeight := m.height - 4
	if welcomeHeight < 1 {
		welcomeHeight = m.height
	}

	centered := lipgloss.Place(
		m.width,
		welcomeHeight,
		lipgloss.Center,
		lipgloss.Center,
		content,
	)

	return centered + "\n" + credits
}

const logo = `
██████╗  ██████╗  ██████╗██╗  ██╗██╗     ███████╗███╗   ██╗███████╗
██╔══██╗██╔═══██╗██╔════╝██║ ██╔╝██║     ██╔════╝████╗  ██║██╔════╝
██║  ██║██║   ██║██║     █████╔╝ ██║     █████╗  ██╔██╗ ██║███████╗
██║  ██║██║   ██║██║     ██╔═██╗ ██║     ██╔══╝  ██║╚██╗██║╚════██║
██████╔╝╚██████╔╝╚██████╗██║  ██╗███████╗███████╗██║ ╚████║███████║
╚═════╝  ╚═════╝  ╚═════╝╚═╝  ╚═╝╚══════╝╚══════╝╚═╝  ╚═══╝╚══════╝`
