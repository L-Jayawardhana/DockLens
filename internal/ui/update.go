package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.keepSelectionVisible()

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.showLogo {
			return m.handleWelcomeKey(msg)
		}
		if m.confirm != nil {
			return m.handleConfirmKey(msg)
		}
		if m.showHelp {
			return m.handleHelpKey(msg), nil
		}
		if m.showContextMenu {
			return m.handleContextMenuKey(msg)
		}
		return m.handleKey(msg)

	case dataMsg:
		// Items change position, e.g. containers are sorted running-first.
		// Follow the selected one so the selection doesn't jump.
		selected := m.selectionKey()
		wasUp := false
		if m.logStream != nil {
			for _, c := range m.containers {
				if c.ID == m.logStream.id {
					wasUp = c.Status == docker.StatusRunning
				}
			}
		}
		m.containers = msg.containers
		m.images = msg.images
		m.volumes = msg.volumes
		m.networks = msg.networks
		m.systemInfo = msg.system
		m.applyVolumeSizes()
		m.selectKey(selected)
		m.fetching = false
		var again tea.Cmd
		if m.refetch {
			m.refetch = false
			again = m.refresh()
		} else {
			for _, id := range m.settled {
				if m.inFlight[id] == 0 { // no newer action since
					delete(m.pending, id)
				}
			}
			m.settled = nil
		}
		reconnected := m.lastErr != ""
		m.lastErr = ""
		m.clampSelection()
		m.keepSelectionVisible()
		if m.showContextMenu && m.selectionKey() != m.contextMenuKey {
			// The item is gone; the menu would act on whatever took its place.
			m.showContextMenu = false
			m.statusMsg = "Menu closed: the selected item no longer exists"
		}

		// A stream ends when its container stops or the daemon goes away. Pick
		// the logs back up once the container runs again. A stream that failed
		// without delivering anything (e.g. a logging driver that can't be
		// read) isn't worth retrying on every refresh. While paused, leave the
		// lines the user is reading alone.
		restart := false
		if s := m.logStream; s != nil && s.ended && !m.logPaused && (s.err == nil || s.gotLines || !wasUp || reconnected) {
			for _, c := range m.containers {
				if c.ID == s.id && c.Status == docker.StatusRunning {
					restart = true
				}
			}
		}
		cmd := tea.Batch(again, m.maybeFetchHistory(), m.syncLogStream(restart))
		return m, cmd

	case diskUsageMsg:
		m.fetchingDisk = false
		m.diskFetched = time.Now()
		if msg.err == nil {
			m.diskUsage = msg.usage
			m.applyVolumeSizes()
		}
		if m.refetchDisk {
			m.refetchDisk = false
			cmd := m.refreshDiskUsage()
			return m, cmd
		}

	case fetchErrMsg:
		m.fetching = false
		m.refetch = false // the next tick fetches anyway
		// Without a client, keep the reason it couldn't be created.
		if m.cli != nil || m.lastErr == "" {
			m.lastErr = msg.err.Error()
		}

	case errorMsg:
		m.statusMsg = fmt.Sprintf("Error: %v", msg.err)
		for _, id := range m.finishPending(msg.ids) {
			delete(m.pending, id)
		}
		if slices.Contains(msg.ids, m.relogOnDone) {
			m.relogOnDone = ""
		}
		cmd := tea.Batch(m.refreshAfterChange(), m.diskChanged(msg.ids))
		return m, cmd

	case actionDoneMsg:
		m.statusMsg = msg.status
		m.settled = append(m.settled, m.finishPending(msg.ids)...)
		var relog tea.Cmd
		if slices.Contains(msg.ids, m.relogOnDone) {
			if m.logStream != nil && m.logStream.id == m.relogOnDone {
				relog = m.syncLogStream(true)
			}
			m.relogOnDone = ""
		}
		cmd := tea.Batch(m.refreshAfterChange(), m.diskChanged(msg.ids), relog)
		return m, cmd

	case logLinesMsg:
		cmd := m.handleLogLines(msg)
		return m, cmd

	case logEndMsg:
		m.handleLogEnd(msg)

	case shellWindowMsg:
		return m.handleShellWindow(msg)

	case shellExitMsg:
		cmd := m.handleShellExit(msg)
		return m, cmd

	case historyMsg:
		for i := range msg.layers {
			msg.layers[i].CreatedBy = sanitizeLine(msg.layers[i].CreatedBy)
		}
		m.imageHistory[msg.id] = msg.layers
		if msg.err != nil {
			m.historyErr[msg.id] = true
		}

	case systemPruneDoneMsg:
		m.statusMsg = fmt.Sprintf("Prune complete: removed %d items, reclaimed %s", msg.removed, formatBytes(int64(msg.reclaimed)))
		cmd := tea.Batch(m.refreshAfterChange(), m.refreshDiskUsage())
		return m, cmd

	case tickMsg:
		cmds := []tea.Cmd{tick(), m.refresh()}
		if time.Since(m.diskFetched) >= diskUsageEvery {
			cmds = append(cmds, m.refreshDiskUsage())
		}
		return m, tea.Batch(cmds...)
	}

	return m, nil
}

func (m Model) handleWelcomeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.showLogo = false
		return m, nil
	case "q", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	listLen := m.currentListLen()

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "?":
		m.showHelp = true
		m.helpScroll = 0

	// Tab switching
	case "tab", "l", "right":
		m.switchTab((m.activeTab + 1) % tabCount)

	case "shift+tab", "h", "left":
		m.switchTab((m.activeTab - 1 + tabCount) % tabCount)

	case "1", "2", "3", "4", "5":
		m.switchTab(Tab(msg.String()[0] - '1'))

	// List navigation
	case "j", "down":
		if m.selectedIndex < listLen-1 {
			m.selectedIndex++
			m.detailScrollOffset = 0
		}

	case "k", "up":
		if m.selectedIndex > 0 {
			m.selectedIndex--
			m.detailScrollOffset = 0
		}

	case "g":
		m.selectedIndex = 0
		m.listScrollOffset = 0

	case "G":
		if listLen > 0 {
			m.selectedIndex = listLen - 1
		}

	// Detail panel scroll
	case "J":
		if m.activeTab == TabContainers {
			m.scrollLogs(-1)
		} else if m.detailScrollOffset < m.detailScrollMax() {
			m.detailScrollOffset++
		}

	case "K":
		if m.activeTab == TabContainers {
			m.scrollLogs(1)
		} else if m.detailScrollOffset > 0 {
			m.detailScrollOffset--
		}

	case "f":
		if m.activeTab == TabContainers {
			m.toggleLogFollow()
		}

	// Context menu
	case "enter", " ":
		// space on a group header collapses/expands it
		if r, ok := m.selectedRow(); ok && r.header && msg.String() == " " {
			m.collapsed[r.group] = !m.collapsed[r.group]
			break
		}
		if m.activeTab == TabSystem {
			if m.selectedIndex == 2 {
				return m.askPrune(), nil
			}
			return m, nil
		}
		if listLen > 0 {
			m.showContextMenu = true
			m.contextMenuIdx = 0
			m.contextMenuKey = m.selectionKey()
		}

	case "p":
		if m.activeTab == TabSystem {
			return m.askPrune(), nil
		}

	case "e", "E": // e: new terminal window, E: this terminal
		if m.activeTab != TabContainers {
			break
		}
		if c, ok := m.selectedContainer(); ok {
			return m.openShell(c, msg.String() == "e")
		}
		if r, ok := m.selectedRow(); ok && r.header {
			m.statusMsg = "Select a container in the group to open a shell ([j])"
		}

	// Container quick actions, shown in the right panel's ACTIONS bar.
	case "s", "r", "d":
		if m.activeTab != TabContainers || listLen == 0 {
			break
		}
		if r, _ := m.selectedRow(); r.header {
			members := m.groupMembers(r.group)
			if m.groupBusy(members) {
				break
			}
			switch msg.String() {
			case "s":
				if countUp(members) < len(members) {
					return m.runMenuAction("Start All")
				}
				return m.runMenuAction("Stop All")
			case "r":
				return m.runMenuAction("Restart All")
			case "d":
				return m.runMenuAction("Remove All")
			}
		}
		c, ok := m.selectedContainer()
		if !ok {
			break
		}
		if _, busy := m.pending[c.ID]; busy {
			break
		}
		switch msg.String() {
		case "s":
			if c.Status.IsUp() {
				return m.runMenuAction("Stop")
			}
			return m.runMenuAction("Start")
		case "r":
			return m.runMenuAction("Restart")
		case "d":
			return m.runMenuAction("Remove")
		}
	}

	m.keepSelectionVisible()
	cmd := tea.Batch(m.maybeFetchHistory(), m.syncLogStream(false))
	return m, cmd
}

func (m Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	c := m.confirm
	m.confirm = nil
	switch msg.String() {
	case "y", "Y":
		m.statusMsg = "Working..."
		m.markPending(c.pendingIDs, c.pendingLabel)
		return m, c.cmd
	}
	m.statusMsg = "Cancelled"
	return m, nil
}

func (m Model) askPrune() Model {
	m.confirm = &confirmAction{
		prompt: "Prune unused data?",
		cmd:    m.runSystemPrune(),
	}
	return m
}

func (m Model) handleContextMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	actions := m.contextMenuActions()
	switch msg.String() {
	case "j", "down":
		if m.contextMenuIdx < len(actions)-1 {
			m.contextMenuIdx++
		}
	case "k", "up":
		if m.contextMenuIdx > 0 {
			m.contextMenuIdx--
		}
	case "esc", "q":
		m.showContextMenu = false
	case "enter":
		m.showContextMenu = false
		if m.contextMenuIdx < len(actions) {
			return m.runMenuAction(strings.TrimSpace(actions[m.contextMenuIdx]))
		}
	}
	return m, nil
}

func (m Model) runMenuAction(action string) (tea.Model, tea.Cmd) {
	if m.selectedIndex >= m.currentListLen() {
		return m, nil
	}
	ask := func(prompt string, cmd tea.Cmd) (tea.Model, tea.Cmd) {
		m.confirm = &confirmAction{prompt: prompt, cmd: cmd}
		return m, nil
	}

	switch m.activeTab {
	case TabContainers:
		if r, _ := m.selectedRow(); r.header {
			return m.runGroupAction(action, r.group)
		}
		c, ok := m.selectedContainer()
		if !ok {
			return m, nil
		}
		id := c.ID
		if _, busy := m.pending[id]; busy {
			switch action {
			case "Start", "Stop", "Restart", "Remove": // Kill may overtake a slow stop
				m.statusMsg = c.Name + " is busy — wait for the current action to finish"
				return m, nil
			}
		}
		switch action {
		case "Open Shell":
			return m.openShell(c, true)
		case "Open Shell Here":
			return m.openShell(c, false)
		case "Follow Logs":
			m.logPaused = false
			m.logScrollback = 0
			return m, m.syncLogStream(false)
		case "Start":
			m.markPending([]string{id}, "starting")
			m.relogOnDone = id
			return m, m.dockerAction("start "+c.Name, []string{id}, func(ctx context.Context) error {
				return m.cli.StartContainer(ctx, id)
			})
		case "Stop":
			m.statusMsg = "Stopping " + c.Name + "..."
			m.markPending([]string{id}, "stopping")
			return m, m.dockerAction("stop "+c.Name, []string{id}, func(ctx context.Context) error {
				return m.cli.StopContainer(ctx, id)
			})
		case "Restart":
			m.statusMsg = "Restarting " + c.Name + "..."
			m.markPending([]string{id}, "restarting")
			m.relogOnDone = id
			return m, m.dockerAction("restart "+c.Name, []string{id}, func(ctx context.Context) error {
				return m.cli.RestartContainer(ctx, id)
			})
		case "Kill":
			m.confirm = &confirmAction{
				prompt: "Kill container " + c.Name + "?",
				cmd: m.dockerAction("kill "+c.Name, []string{id}, func(ctx context.Context) error {
					return m.cli.KillContainer(ctx, id)
				}),
				pendingIDs: []string{id}, pendingLabel: "killing",
			}
			return m, nil
		case "Remove":
			if c.Status.IsUp() {
				m.statusMsg = c.Name + " is running — stop it first ([s])"
				return m, nil
			}
			m.confirm = &confirmAction{
				prompt: "Remove container " + c.Name + "?",
				cmd: m.dockerAction("remove "+c.Name, []string{id}, func(ctx context.Context) error {
					return m.cli.RemoveContainer(ctx, id)
				}),
				pendingIDs: []string{id}, pendingLabel: "removing",
			}
			return m, nil
		}
	case TabImages:
		img := m.images[m.selectedIndex]
		// Remove by reference when tagged, so an image with several tags only loses this one.
		ref := img.ID
		if img.Name != "<none>" {
			ref = img.Name + ":" + img.Tag
		}
		if action == "Remove Image" {
			return ask("Remove image "+ref+"?", m.dockerAction("remove "+ref, nil, func(ctx context.Context) error {
				return m.cli.RemoveImage(ctx, ref)
			}))
		}
	case TabVolumes:
		name := m.volumes[m.selectedIndex].Name
		if action == "Remove Volume" {
			return ask("Remove volume "+name+"? Its data will be lost.", m.dockerAction("remove volume "+name, nil, func(ctx context.Context) error {
				return m.cli.RemoveVolume(ctx, name)
			}))
		}
	case TabNetworks:
		n := m.networks[m.selectedIndex]
		if action == "Remove Network" {
			return ask("Remove network "+n.Name+"?", m.dockerAction("remove network "+n.Name, nil, func(ctx context.Context) error {
				return m.cli.RemoveNetwork(ctx, n.ID)
			}))
		}
	}
	return m, nil
}

// detailScrollMax is the largest J/K offset for the image layer list.
// (Container logs scroll separately; see scrollLogs.)
func (m Model) detailScrollMax() int {
	switch {
	case m.activeTab == TabImages && m.selectedIndex < len(m.images):
		return len(m.imageHistory[m.images[m.selectedIndex].ID]) - 1
	}
	return 0
}

// clampSelection keeps the selection valid after the list shrinks
// (e.g. a container was removed outside DockLens).
func (m *Model) clampSelection() {
	n := m.currentListLen()
	if m.selectedIndex >= n {
		m.selectedIndex = n - 1
	}
	if m.selectedIndex < 0 {
		m.selectedIndex = 0
	}
	if m.listScrollOffset > m.selectedIndex {
		m.listScrollOffset = m.selectedIndex
	}
}

// itemKeys identifies the entries of the current tab's list across refreshes.
func (m Model) itemKeys() []string {
	var keys []string
	switch m.activeTab {
	case TabContainers:
		for _, r := range m.containerRows() {
			keys = append(keys, r.key(m))
		}
	case TabImages:
		for _, img := range m.images {
			keys = append(keys, img.ID+" "+img.Name+":"+img.Tag)
		}
	case TabVolumes:
		for _, v := range m.volumes {
			keys = append(keys, v.Name)
		}
	case TabNetworks:
		for _, n := range m.networks {
			keys = append(keys, n.ID)
		}
	}
	return keys
}

// selectionKey is the selected entry's key, or "" if there is none.
func (m Model) selectionKey() string {
	if keys := m.itemKeys(); m.selectedIndex < len(keys) {
		return keys[m.selectedIndex]
	}
	return ""
}

// selectKey moves the cursor to the entry with the given key, if present.
func (m *Model) selectKey(key string) {
	if i := slices.Index(m.itemKeys(), key); i >= 0 {
		m.selectedIndex = i
	}
}

// diskChanged refreshes disk usage after an action on something other than
// containers: images, volumes, networks or a prune.
func (m *Model) diskChanged(containerIDs []string) tea.Cmd {
	if len(containerIDs) > 0 {
		return nil
	}
	return m.refreshDiskUsage()
}

// applyVolumeSizes fills in volume sizes, which only the disk usage call reports.
func (m *Model) applyVolumeSizes() {
	for i, v := range m.volumes {
		if size, ok := m.diskUsage.VolumeSizes[v.Name]; ok {
			m.volumes[i].Size = size
		}
	}
}

func (m *Model) switchTab(t Tab) {
	m.activeTab = t
	m.selectedIndex = 0
	m.listScrollOffset = 0
	m.detailScrollOffset = 0
}

// keepSelectionVisible scrolls the list so the selected row is on screen.
func (m *Model) keepSelectionVisible() {
	visibleRows := m.listVisibleRows()
	if m.selectedIndex >= m.listScrollOffset+visibleRows {
		m.listScrollOffset = m.selectedIndex - visibleRows + 1
	}
	if m.selectedIndex < m.listScrollOffset {
		m.listScrollOffset = m.selectedIndex
	}
}

func (m Model) currentListLen() int {
	switch m.activeTab {
	case TabContainers:
		return len(m.containerRows())
	case TabImages:
		return len(m.images)
	case TabVolumes:
		return len(m.volumes)
	case TabNetworks:
		return len(m.networks)
	case TabSystem:
		return 3
	}
	return 0
}

func (m Model) listVisibleRows() int {
	// body (height-7) - panel borders (2) - list title, padding and divider (3)
	if rows := m.height - 12; rows > 0 {
		return rows
	}
	return 1
}
