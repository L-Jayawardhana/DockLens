package ui

import (
	"context"
	"errors"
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

// Every request to the daemon has a deadline. Without one, a request that never
// gets an answer (Docker's VM paused, the laptop slept) would block refreshing
// for good.
const (
	fetchTimeout     = 15 * time.Second
	diskUsageTimeout = 2 * time.Minute
	pruneTimeout     = 10 * time.Minute
	actionTimeout    = 5 * time.Minute // stopping waits for the container's grace period

	// Disk usage is expensive for the daemon, notably in Docker Desktop's VM.
	diskUsageEvery = 30 * time.Second
)

var errNoClient = errors.New("docker client not initialized")

func (m Model) fetchData(prev []docker.Container) tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return fetchErrMsg{err: errNoClient}
		}

		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		// If the daemon is unreachable, keep showing the last known data.
		c, err := m.cli.Containers(ctx, prev)
		if err != nil {
			return fetchErrMsg{err: err}
		}
		// Likewise for any single list that fails.
		msg := dataMsg{containers: c, images: m.images, volumes: m.volumes, networks: m.networks, system: m.systemInfo}
		if i, err := m.cli.Images(ctx); err == nil {
			msg.images = i
		}
		if v, err := m.cli.Volumes(ctx); err == nil {
			msg.volumes = v
		}
		if n, err := m.cli.Networks(ctx); err == nil {
			msg.networks = n
		}
		if s, err := m.cli.SystemInfo(ctx); err == nil {
			msg.system = s
		}
		return msg
	}
}

func (m Model) fetchDiskUsage() tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return diskUsageMsg{err: errNoClient}
		}
		ctx, cancel := context.WithTimeout(context.Background(), diskUsageTimeout)
		defer cancel()
		du, err := m.cli.DiskUsage(ctx)
		return diskUsageMsg{usage: du, err: err}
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

// refreshAfterChange is refresh for when something was just changed: if a
// fetch is already running, its data may predate the change, so another
// follows it.
func (m *Model) refreshAfterChange() tea.Cmd {
	if m.fetching {
		m.refetch = true
		return nil
	}
	return m.refresh()
}

func (m *Model) refreshDiskUsage() tea.Cmd {
	if m.fetchingDisk {
		m.refetchDisk = true // the running one may predate a change
		return nil
	}
	m.fetchingDisk = true
	return m.fetchDiskUsage()
}

func (m Model) fetchHistoryCmd(id string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		defer cancel()
		layers, err := m.cli.ImageHistory(ctx, id)
		if err != nil {
			layers = []docker.Layer{{CreatedBy: "failed to load history: " + err.Error()}}
		}
		return historyMsg{id: id, layers: layers, err: err}
	}
}

// maybeFetchHistory starts loading the layer history of the selected image
// if it has not been requested yet.
func (m Model) maybeFetchHistory() tea.Cmd {
	if m.cli == nil || m.activeTab != TabImages || m.selectedIndex >= len(m.images) {
		return nil
	}
	id := m.images[m.selectedIndex].ID
	if m.historyErr[id] {
		delete(m.historyErr, id) // try again, showing the error meanwhile
		return m.fetchHistoryCmd(id)
	}
	if _, ok := m.imageHistory[id]; ok {
		return nil
	}
	m.imageHistory[id] = nil
	return m.fetchHistoryCmd(id)
}

// dockerAction runs fn against the daemon and reports the result as a status
// message. ids are the containers it acts on, if any.
func (m Model) dockerAction(desc string, ids []string, fn func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return errorMsg{err: errNoClient, ids: ids}
		}
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		if err := fn(ctx); err != nil {
			return errorMsg{err: fmt.Errorf("%s: %w", desc, err), ids: ids}
		}
		return actionDoneMsg{status: desc + " ✓", ids: ids}
	}
}

// markPending shows label on the containers until the action started for them
// finishes.
func (m Model) markPending(ids []string, label string) {
	for _, id := range ids {
		m.pending[id] = label
		m.inFlight[id]++
	}
}

// finishPending records that an action on ids finished and returns the ones
// with no other action still running.
func (m Model) finishPending(ids []string) []string {
	var idle []string
	for _, id := range ids {
		if m.inFlight[id]--; m.inFlight[id] <= 0 {
			delete(m.inFlight, id)
			idle = append(idle, id)
		}
	}
	return idle
}

func (m Model) runSystemPrune() tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return errorMsg{err: errNoClient}
		}
		ctx, cancel := context.WithTimeout(context.Background(), pruneTimeout)
		defer cancel()
		r, err := m.cli.Prune(ctx)
		if err != nil {
			return errorMsg{err: err}
		}
		return systemPruneDoneMsg{reclaimed: r.Reclaimed, removed: r.Removed}
	}
}
