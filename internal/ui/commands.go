package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	tea "github.com/charmbracelet/bubbletea"
)

func tick() tea.Cmd {
	return tea.Tick(3*time.Second, func(t time.Time) tea.Msg {
		return tickMsg{}
	})
}

func (m Model) fetchData(prev []docker.Container) tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return fetchErrMsg{err: fmt.Errorf("docker client not initialized")}
		}

		ctx := context.Background()
		// If the daemon is unreachable, keep showing the last known data.
		c, err := m.cli.Containers(ctx, prev)
		if err != nil {
			return fetchErrMsg{err: err}
		}
		i, _ := m.cli.Images(ctx)
		v, _ := m.cli.Volumes(ctx)
		n, _ := m.cli.Networks(ctx)
		s, _ := m.cli.SystemInfo(ctx)

		return dataMsg{
			containers: c,
			images:     i,
			volumes:    v,
			networks:   n,
			system:     s,
		}
	}
}

// refresh starts a data fetch unless one is already running, so a slow daemon
// doesn't pile up overlapping requests every tick.
func (m *Model) refresh() tea.Cmd {
	if m.fetching {
		return nil
	}
	m.fetching = true
	return m.fetchData(m.containers)
}

func (m Model) fetchHistoryCmd(id string) tea.Cmd {
	return func() tea.Msg {
		layers, err := m.cli.ImageHistory(context.Background(), id)
		if err != nil {
			layers = []docker.Layer{{CreatedBy: "failed to load history: " + err.Error()}}
		}
		return historyMsg{id: id, layers: layers}
	}
}

// maybeFetchHistory starts loading the layer history of the selected image
// if it has not been requested yet.
func (m Model) maybeFetchHistory() tea.Cmd {
	if m.cli == nil || m.activeTab != TabImages || m.selectedIndex >= len(m.images) {
		return nil
	}
	id := m.images[m.selectedIndex].ID
	if _, ok := m.imageHistory[id]; ok {
		return nil
	}
	m.imageHistory[id] = nil
	return m.fetchHistoryCmd(id)
}

// dockerAction runs fn against the daemon and reports the result as a status message.
func (m Model) dockerAction(desc string, fn func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return errorMsg{err: fmt.Errorf("docker client not initialized")}
		}
		if err := fn(context.Background()); err != nil {
			return errorMsg{err: fmt.Errorf("%s: %w", desc, err)}
		}
		return actionDoneMsg{status: desc + " ✓"}
	}
}

func (m Model) runSystemPrune() tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return errorMsg{err: fmt.Errorf("docker client not initialized")}
		}
		r, err := m.cli.Prune(context.Background())
		if err != nil {
			return errorMsg{err: err}
		}
		return systemPruneDoneMsg{reclaimed: r.Reclaimed, removed: r.Removed}
	}
}
