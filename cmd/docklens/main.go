// Command docklens is a terminal UI for monitoring and managing Docker.
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	"github.com/L-Jayawardhana/DockLens/internal/ui"
)

// Set by GoReleaser via -ldflags at build time; defaults apply to `go run`.
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("docklens %s (%s, built %s)\n", Version, Commit, BuildDate)
		return
	}

	// Pass a nil interface (not a nil *docker.Client) when connecting fails,
	// so the UI's "not connected" checks work.
	var api ui.Docker
	cli, err := docker.New()
	if err == nil {
		api = cli
		defer cli.Close()
	}

	// Mouse capture is not enabled: nothing handles mouse events, and capturing
	// them would stop users from selecting/copying text such as log lines.
	p := tea.NewProgram(ui.New(api, Version, err), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running program: %v\n", err)
		os.Exit(1)
	}
}
