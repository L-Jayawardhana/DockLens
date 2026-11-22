package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

// The Containers tab groups containers by Docker Compose project. Each group
// has a header row; selecting it shows a project summary and makes s/r/d and
// the actions menu apply to every container in the group.

// containerRow is one line of the Containers list: a group header, or a
// container (idx into m.containers).
type containerRow struct {
	header bool
	group  string // Compose project; "" for standalone containers
	idx    int
}

// key identifies a row across refreshes, so the selection can follow it.
func (r containerRow) key(m Model) string {
	if r.header {
		return "group:" + r.group
	}
	return "container:" + m.containers[r.idx].ID
}

// displayName drops the Compose project from a grouped container's name, since
// the group header already shows it: "shop-web-1" → "web-1",
// "supabase_db_shop" → "supabase_db". The full name is in the detail panel.
func displayName(c docker.Container) string {
	p := c.Project
	if p == "" {
		return c.Name
	}
	n := c.Name
	for _, sep := range []string{"-", "_"} {
		if strings.HasPrefix(n, p+sep) && len(n) > len(p)+1 {
			return n[len(p)+1:]
		}
		if strings.HasSuffix(n, sep+p) && len(n) > len(p)+1 {
			return n[:len(n)-len(p)-1]
		}
	}
	return n
}

func groupTitle(group string) string {
	if group == "" {
		return "Standalone"
	}
	return group
}

// grouped reports whether any container belongs to a Compose project. If none
// does, the list stays flat with no headers.
func (m Model) grouped() bool {
	for _, c := range m.containers {
		if c.Project != "" {
			return true
		}
	}
	return false
}

// containerRows builds the visible rows: projects alphabetically, standalone
// containers last, members hidden for collapsed groups.
func (m Model) containerRows() []containerRow {
	var rows []containerRow
	if !m.grouped() {
		for i := range m.containers {
			rows = append(rows, containerRow{idx: i})
		}
		return rows
	}
	members := map[string][]int{}
	for i, c := range m.containers {
		members[c.Project] = append(members[c.Project], i)
	}
	groups := make([]string, 0, len(members))
	for g := range members {
		groups = append(groups, g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if (groups[i] == "") != (groups[j] == "") {
			return groups[j] == "" // standalone last
		}
		return groups[i] < groups[j]
	})
	for _, g := range groups {
		rows = append(rows, containerRow{header: true, group: g})
		if m.collapsed[g] {
			continue
		}
		for _, i := range members[g] {
			rows = append(rows, containerRow{group: g, idx: i})
		}
	}
	return rows
}

func (m Model) selectedRow() (containerRow, bool) {
	rows := m.containerRows()
	if m.activeTab != TabContainers || m.selectedIndex >= len(rows) {
		return containerRow{}, false
	}
	return rows[m.selectedIndex], true
}

// selectedContainer returns the container under the cursor, if the cursor is
// on a container (not a group header).
func (m Model) selectedContainer() (docker.Container, bool) {
	r, ok := m.selectedRow()
	if !ok || r.header {
		return docker.Container{}, false
	}
	return m.containers[r.idx], true
}

func (m Model) groupMembers(group string) []docker.Container {
	var out []docker.Container
	for _, c := range m.containers {
		if c.Project == group {
			out = append(out, c)
		}
	}
	return out
}

func countUp(cs []docker.Container) int {
	n := 0
	for _, c := range cs {
		if c.Status.IsUp() {
			n++
		}
	}
	return n
}

func (m Model) groupBusy(members []docker.Container) bool {
	for _, c := range members {
		if _, ok := m.pending[c.ID]; ok {
			return true
		}
	}
	return false
}

// selectRowKey moves the cursor to the row with the given key, if present.
func (m *Model) selectRowKey(key string) {
	if key == "" {
		return
	}
	for i, r := range m.containerRows() {
		if r.key(*m) == key {
			m.selectedIndex = i
			return
		}
	}
}

// ─── Group actions ────────────────────────────────────────────────────────────

// groupAction runs op on every id concurrently and reports one summary.
// Partial failures still refresh, so successful containers update.
func (m Model) groupAction(desc string, ids []string, op func(ctx context.Context, id string) error) tea.Cmd {
	return func() tea.Msg {
		if m.cli == nil {
			return errorMsg{err: errNoClient, ids: ids}
		}
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		var (
			wg   sync.WaitGroup
			mu   sync.Mutex
			errs []error
		)
		for _, id := range ids {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				if err := op(ctx, id); err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}(id)
		}
		wg.Wait()
		if len(errs) > 0 {
			return actionDoneMsg{ids: ids, status: fmt.Sprintf("%s: %d ok, %d failed — %v",
				desc, len(ids)-len(errs), len(errs), errs[0])}
		}
		return actionDoneMsg{ids: ids, status: fmt.Sprintf("%s ✓ (%d containers)", desc, len(ids))}
	}
}

func (m Model) runGroupAction(action, group string) (tea.Model, tea.Cmd) {
	members := m.groupMembers(group)
	title := groupTitle(group)
	if action != "Kill All" && m.groupBusy(members) {
		m.statusMsg = title + " is busy — wait for the current action to finish"
		return m, nil
	}
	var up, down []string
	for _, c := range members {
		if c.Status.IsUp() {
			up = append(up, c.ID)
		} else {
			down = append(down, c.ID)
		}
	}
	all := append(append([]string(nil), up...), down...)
	ask := func(prompt string, ids []string, label string, cmd tea.Cmd) (tea.Model, tea.Cmd) {
		m.confirm = &confirmAction{prompt: prompt, cmd: cmd, pendingIDs: ids, pendingLabel: label}
		return m, nil
	}

	switch action {
	case "Start All":
		if len(down) == 0 {
			m.statusMsg = title + ": all containers are already up"
			return m, nil
		}
		m.markPending(down, "starting")
		m.statusMsg = fmt.Sprintf("Starting %d containers in %s...", len(down), title)
		return m, m.groupAction("start "+title, down, m.cli.StartContainer)
	case "Stop All":
		if len(up) == 0 {
			m.statusMsg = title + ": all containers are already down"
			return m, nil
		}
		m.markPending(up, "stopping")
		m.statusMsg = fmt.Sprintf("Stopping %d containers in %s...", len(up), title)
		return m, m.groupAction("stop "+title, up, m.cli.StopContainer)
	case "Restart All":
		m.markPending(all, "restarting")
		m.statusMsg = fmt.Sprintf("Restarting %d containers in %s...", len(all), title)
		return m, m.groupAction("restart "+title, all, m.cli.RestartContainer)
	case "Kill All":
		if len(up) == 0 {
			m.statusMsg = title + ": nothing is running"
			return m, nil
		}
		return ask(fmt.Sprintf("Kill %d running containers in %s?", len(up), title), up, "killing",
			m.groupAction("kill "+title, up, m.cli.KillContainer))
	case "Remove All":
		if len(up) > 0 {
			m.statusMsg = fmt.Sprintf("%s has %d running containers — stop the group first ([s])", title, len(up))
			return m, nil
		}
		return ask(fmt.Sprintf("Remove all %d containers in %s?", len(all), title), all, "removing",
			m.groupAction("remove "+title, all, m.cli.RemoveContainer))
	}
	return m, nil
}

// ─── Rendering ────────────────────────────────────────────────────────────────

// groupColor is green when every container is up, red when none is, yellow
// when mixed.
func groupColor(up, total int) lipgloss.TerminalColor {
	switch {
	case total > 0 && up == total:
		return colorGreen
	case up == 0:
		return colorRed
	}
	return colorYellow
}

// renderGroupHeader is the list row for a group: ▾ name ........ 3/6
func (m Model) renderGroupHeader(r containerRow, w int, selected bool) string {
	members := m.groupMembers(r.group)
	up := countUp(members)
	arrow := "▾"
	if m.collapsed[r.group] {
		arrow = "▸"
	}
	count := fmt.Sprintf("%d/%d", up, len(members))
	if m.groupBusy(members) {
		count = "◌ " + count
	}
	nameW := max(w-lipgloss.Width(count)-8, 1)
	name := truncate(groupTitle(r.group), nameW)
	gap := max(w-6-lipgloss.Width(name)-lipgloss.Width(count), 1)
	line := arrow + " " + lipgloss.NewStyle().Bold(true).Render(name) +
		strings.Repeat(" ", gap) + lipgloss.NewStyle().Foreground(groupColor(up, len(members))).Render(count)
	if selected {
		return selectedItemStyle.Width(w).Render("▶ " + line)
	}
	return listItemStyle.Width(w).Foreground(colorCyan).Render("  " + line)
}

func (m Model) renderGroupDetail(group string, w, h int) string {
	members := m.groupMembers(group)
	up := countUp(members)
	busy := m.groupBusy(members)
	title := "PROJECT: " + group
	if group == "" {
		title = "STANDALONE CONTAINERS"
	}

	var sb strings.Builder
	badge := lipgloss.NewStyle().Foreground(colorBg).Bold(true).Padding(0, 1).
		Background(groupColor(up, len(members))).
		Render(fmt.Sprintf("%d/%d UP", up, len(members)))
	sb.WriteString(detailSectionStyle.Render("  "+title) + "  " + badge + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n")
	sb.WriteString(m.renderGroupActions(up, len(members), busy, w) + "\n\n")

	var cpu, mem float64
	dir := ""
	for _, c := range members {
		cpu += c.CPU
		mem += c.Memory
		if dir == "" {
			dir = c.ProjectDir
		}
	}
	rows := [][]string{
		{"Containers", fmt.Sprintf("%d  (%d up, %d down)", len(members), up, len(members)-up)},
		{"Total CPU", fmt.Sprintf("%.1f%%", cpu)},
		{"Total Memory", fmt.Sprintf("%.1f MiB", mem)},
	}
	if dir != "" {
		rows = append(rows, []string{"Directory", truncate(dir, w-22)})
	}
	for _, row := range rows {
		sb.WriteString(fmt.Sprintf("  %s  %s\n", detailKeyStyle.Render(row[0]), detailValStyle.Render(row[1])))
	}

	sb.WriteString("\n" + detailSectionStyle.Render("  CONTAINERS") + "\n")
	sb.WriteString(dividerStyle.Render(strings.Repeat("─", w)) + "\n")
	visible := max(h-strings.Count(sb.String(), "\n")-3, 1)
	nameW := max(w-36, 10)
	for i, c := range members {
		if i == visible-1 && len(members) > visible {
			sb.WriteString(keyDescStyle.Render(fmt.Sprintf("  … %d more", len(members)-i)) + "\n")
			break
		}
		dot := statusDot(c.Status)
		if _, ok := m.pending[c.ID]; ok {
			dot = statusPausedStyle.Render("◌")
		}
		stats := keyDescStyle.Render(string(c.Status))
		if c.Status == docker.StatusRunning {
			stats = fmt.Sprintf("%5.1f%%  %7.1f MiB", c.CPU, c.Memory)
		}
		sb.WriteString(fmt.Sprintf("  %s %-*s  %s\n", dot, nameW, truncate(displayName(c), nameW), stats))
	}

	sb.WriteString("\n" + dividerStyle.Render(strings.Repeat("─", w)) + "\n")
	hint := "  [enter] group actions  [space] collapse/expand  [j] open a container"
	if lipgloss.Width(hint) > w {
		hint = "  [enter] actions  [space] collapse/expand"
	}
	sb.WriteString(keyDescStyle.Render(hint))
	return sb.String()
}

func (m Model) renderGroupActions(up, total int, busy bool, w int) string {
	if busy {
		return "  " + lipgloss.NewStyle().Foreground(colorYellow).Render("Working… group actions are disabled until Docker responds.")
	}
	var btns []actionBtn
	switch {
	case up == 0:
		btns = []actionBtn{{"s", "Start all (up)", "Start all", colorGreen}, {"d", "Remove all", "Remove all", colorRed}}
	case up < total:
		btns = []actionBtn{{"s", fmt.Sprintf("Start %d down", total-up), fmt.Sprintf("Start %d", total-up), colorGreen},
			{"r", "Restart all", "Restart", colorYellow}}
	default:
		btns = []actionBtn{{"s", "Stop all (down)", "Stop all", colorRed}, {"r", "Restart all", "Restart", colorYellow}}
	}
	return renderActionGrid([]actionRow{{title: "GROUP ACTIONS", btns: btns}}, w)
}
