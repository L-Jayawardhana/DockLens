package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

// fakeDocker is an in-memory Docker for UI tests; no daemon needed.
type fakeDocker struct {
	mu         sync.Mutex // group actions call the fake concurrently
	containers []docker.Container
	images     []docker.Image
	calls      []string
}

func (f *fakeDocker) CLI() docker.CLIConfig {
	return docker.CLIConfig{Args: []string{"--host", "unix:///fake.sock"}}
}
func (f *fakeDocker) DiskUsage(context.Context) (docker.DiskUsage, error) {
	return docker.DiskUsage{}, nil
}
func (f *fakeDocker) DaemonHost() string { return "unix:///fake.sock" }
func (f *fakeDocker) Containers(context.Context, []docker.Container) ([]docker.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]docker.Container(nil), f.containers...), nil
}
func (f *fakeDocker) Images(context.Context) ([]docker.Image, error)     { return f.images, nil }
func (f *fakeDocker) Volumes(context.Context) ([]docker.Volume, error)   { return nil, nil }
func (f *fakeDocker) Networks(context.Context) ([]docker.Network, error) { return nil, nil }
func (f *fakeDocker) SystemInfo(context.Context) (docker.SystemInfo, error) {
	return docker.SystemInfo{}, nil
}
func (f *fakeDocker) ImageHistory(context.Context, string) ([]docker.Layer, error) {
	layers := make([]docker.Layer, 50)
	for i := range layers {
		layers[i] = docker.Layer{CreatedBy: "RUN step", Size: 1024}
	}
	return layers, nil
}
func (f *fakeDocker) FollowLogs(ctx context.Context, _, _ string, emit func([]docker.LogLine) bool) error {
	emit([]docker.LogLine{{Timestamp: "12:00:00", Text: "hello from fake"}})
	<-ctx.Done()
	return nil
}
func (f *fakeDocker) record(op, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, op+" "+id)
	return nil
}
func (f *fakeDocker) StartContainer(_ context.Context, id string) error {
	f.setStatus(id, docker.StatusRunning)
	return f.record("start", id)
}
func (f *fakeDocker) StopContainer(_ context.Context, id string) error {
	f.setStatus(id, docker.StatusStopped)
	return f.record("stop", id)
}
func (f *fakeDocker) RestartContainer(_ context.Context, id string) error {
	return f.record("restart", id)
}
func (f *fakeDocker) KillContainer(_ context.Context, id string) error { return f.record("kill", id) }
func (f *fakeDocker) RemoveContainer(_ context.Context, id string) error {
	return f.record("remove", id)
}
func (f *fakeDocker) RemoveImage(_ context.Context, ref string) error  { return f.record("rmi", ref) }
func (f *fakeDocker) RemoveVolume(_ context.Context, n string) error   { return f.record("rmv", n) }
func (f *fakeDocker) RemoveNetwork(_ context.Context, id string) error { return f.record("rmn", id) }
func (f *fakeDocker) Prune(context.Context) (docker.PruneReport, error) {
	return docker.PruneReport{}, f.record("prune", "")
}
func (f *fakeDocker) setStatus(id string, s docker.ContainerStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.containers {
		if f.containers[i].ID == id {
			f.containers[i].Status = s
		}
	}
}

// drive runs cmd and feeds resulting messages back into the model,
// skipping the blocking log-stream wait and the refresh ticker.
func drive(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(200 * time.Millisecond):
		return m // blocking command (e.g. waiting for more log lines)
	}
	switch msg := msg.(type) {
	case nil, tickMsg:
		return m
	case tea.BatchMsg:
		for _, c := range msg {
			m = drive(m, c)
		}
		return m
	default:
		next, c := m.Update(msg)
		return drive(next.(Model), c)
	}
}

func press(m Model, k string) Model {
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	return drive(next.(Model), cmd)
}

func newTestModel(f *fakeDocker) Model {
	m := New(f, "1.2.3", nil)
	m.width, m.height, m.showLogo = 100, 30, false
	return drive(m, m.fetchData(nil))
}

func TestSelectionClampedWhenListShrinks(t *testing.T) {
	m := New(nil, "dev", nil)
	m.containers = []docker.Container{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	m.selectedIndex = 2
	m.containers = m.containers[:1]
	m.clampSelection()
	if m.selectedIndex != 0 {
		t.Errorf("selectedIndex = %d; want 0", m.selectedIndex)
	}
}

func TestStopFollowsContainerAndShowsStart(t *testing.T) {
	f := &fakeDocker{containers: []docker.Container{
		{ID: "a1", Name: "alpha", Status: docker.StatusRunning},
		{ID: "b2", Name: "beta", Status: docker.StatusRunning},
	}}
	m := newTestModel(f)
	if !strings.Contains(m.View(), "Stop (down)") || !strings.Contains(m.View(), "hello from fake") {
		t.Fatal("running container should show Stop and its live logs")
	}
	m = press(m, "s")
	if len(f.calls) != 1 || f.calls[0] != "stop a1" {
		t.Fatalf("calls = %v", f.calls)
	}
	if m.containers[m.selectedIndex].ID != "a1" || !strings.Contains(m.View(), "Start (up)") {
		t.Error("selection should stay on the stopped container, now offering Start")
	}
}

func TestRemoveRequiresConfirmation(t *testing.T) {
	f := &fakeDocker{containers: []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusStopped}}}
	m := newTestModel(f)
	m = press(m, "d")
	if m.confirm == nil || len(f.calls) != 0 {
		t.Fatal("remove must wait for confirmation")
	}
	m = press(m, "n")
	if len(f.calls) != 0 {
		t.Fatal("cancelled remove still ran")
	}
	m = press(m, "d")
	m = press(m, "y")
	if len(f.calls) != 1 || f.calls[0] != "remove a1" {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestViewNeverTallerThanTerminal(t *testing.T) {
	f := &fakeDocker{}
	for i := 0; i < 60; i++ {
		f.images = append(f.images, docker.Image{ID: string(rune('a'+i%26)) + "img", Name: "repo", Tag: "t"})
	}
	m := newTestModel(f)
	m = press(m, "2") // Images tab, loads 50-layer history
	for _, size := range [][2]int{{80, 20}, {120, 30}} {
		m.width, m.height = size[0], size[1]
		if h := lipgloss.Height(m.View()); h > m.height {
			t.Errorf("%dx%d: view height %d", m.width, m.height, h)
		}
	}
}

func composeFake() *fakeDocker {
	return &fakeDocker{containers: []docker.Container{
		{ID: "db1", Name: "shop_db", Status: docker.StatusRunning, Project: "shop"},
		{ID: "web1", Name: "shop_web", Status: docker.StatusRunning, Project: "shop"},
		{ID: "api1", Name: "blog_api", Status: docker.StatusStopped, Project: "blog"},
		{ID: "solo", Name: "scratch", Status: docker.StatusRunning},
	}}
}

func TestContainersGroupedByProject(t *testing.T) {
	m := newTestModel(composeFake())
	var got []string
	for _, r := range m.containerRows() {
		if r.header {
			got = append(got, "["+groupTitle(r.group)+"]")
		} else {
			got = append(got, m.containers[r.idx].Name)
		}
	}
	want := "[blog] blog_api [shop] shop_db shop_web [Standalone] scratch"
	if strings.Join(got, " ") != want {
		t.Errorf("rows = %v; want %s", got, want)
	}
	v := m.View()
	if !strings.Contains(v, "PROJECT: blog") || !strings.Contains(v, "Start all (up)") {
		t.Error("group header selected first should show the group summary and actions")
	}
}

func TestGroupStopAllAndStartAll(t *testing.T) {
	f := composeFake()
	m := newTestModel(f)
	m = press(m, "j")
	m = press(m, "j") // [shop] header
	if r, _ := m.selectedRow(); !r.header || r.group != "shop" {
		t.Fatalf("selected %+v", r)
	}
	m = press(m, "s")
	if len(f.calls) != 2 || !strings.HasPrefix(f.calls[0], "stop ") || !strings.HasPrefix(f.calls[1], "stop ") {
		t.Fatalf("stop all calls = %v", f.calls)
	}
	if r, _ := m.selectedRow(); !r.header || r.group != "shop" {
		t.Error("selection should stay on the group header after refresh")
	}
	if !strings.Contains(m.View(), "Start all (up)") {
		t.Error("stopped group should offer Start all")
	}
	f.calls = nil
	m = press(m, "s")
	if len(f.calls) != 2 || !strings.HasPrefix(f.calls[0], "start ") {
		t.Errorf("start all calls = %v", f.calls)
	}
	// scratch (standalone) must not be touched by shop's actions
	for _, c := range f.containers {
		if c.ID == "solo" && c.Status != docker.StatusRunning {
			t.Error("standalone container was affected")
		}
	}
}

func TestGroupRemoveAllRefusedWhileRunningAndConfirmed(t *testing.T) {
	f := composeFake()
	m := newTestModel(f)
	m = press(m, "j")
	m = press(m, "j") // [shop], running
	m = press(m, "d")
	if m.confirm != nil || !strings.Contains(m.statusMsg, "stop the group first") {
		t.Fatalf("remove all on running group should be refused: %q", m.statusMsg)
	}
	m = press(m, "g") // [blog], all stopped
	m = press(m, "d")
	if m.confirm == nil {
		t.Fatal("remove all should ask for confirmation")
	}
	m = press(m, "y")
	if len(f.calls) != 1 || f.calls[0] != "remove api1" {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestCollapseGroup(t *testing.T) {
	m := newTestModel(composeFake())
	before := len(m.containerRows())
	m = press(m, " ") // collapse [blog]
	if len(m.containerRows()) != before-1 || !strings.Contains(m.View(), "▸") {
		t.Error("collapse should hide the group's container")
	}
	m = press(m, " ")
	if len(m.containerRows()) != before {
		t.Error("expand should show it again")
	}
}

func TestEnterOnGroupOpensGroupMenu(t *testing.T) {
	m := newTestModel(composeFake())
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if !m.showContextMenu || !strings.Contains(m.View(), "Stop All") {
		t.Error("enter on a group header should open the group actions menu")
	}
}

func TestDisplayNameStripsProject(t *testing.T) {
	cases := map[[2]string]string{
		{"shop-web-1", "shop"}:               "web-1",
		{"supabase_db_carftArt", "carftArt"}: "supabase_db",
		{"custom", "shop"}:                   "custom",
		{"shop", "shop"}:                     "shop",
		{"loner", ""}:                        "loner",
	}
	for in, want := range cases {
		if got := displayName(docker.Container{Name: in[0], Project: in[1]}); got != want {
			t.Errorf("displayName(%q in %q) = %q; want %q", in[0], in[1], got, want)
		}
	}
}

func TestShellArgs(t *testing.T) {
	got := strings.Join(shellArgs(docker.CLIConfig{Args: []string{"--context", "colima"}}, "abc123", "xterm-256color"), " ")
	want := "--context colima exec -it -e TERM=xterm-256color abc123 sh -c " + shellScript
	if got != want {
		t.Errorf("got %q", got)
	}
	if strings.Contains(strings.Join(shellArgs(docker.CLIConfig{}, "abc", ""), " "), "TERM") {
		t.Error("TERM should be omitted when unset")
	}
}

func TestShellOnlyForRunningContainers(t *testing.T) {
	f := &fakeDocker{containers: []docker.Container{
		{ID: "a1", Name: "alpha", Status: docker.StatusRunning},
		{ID: "b2", Name: "beta", Status: docker.StatusStopped},
	}}
	m := newTestModel(f)
	if v := m.View(); !strings.Contains(v, "e  New window") || !strings.Contains(v, "E  This terminal") {
		t.Error("running container should show both shell options")
	}
	m = press(m, "j") // beta, stopped
	if strings.Contains(m.View(), "New window") {
		t.Error("stopped container should not show shell options")
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	m = next.(Model)
	if cmd != nil || !strings.Contains(m.statusMsg, "not running") {
		t.Errorf("e on stopped container: cmd=%v status=%q", cmd != nil, m.statusMsg)
	}
}

func TestShellExitStatus(t *testing.T) {
	m := New(nil, "dev", nil)
	m.handleShellExit(shellExitMsg{name: "alpha"})
	if m.statusMsg != "Left alpha" {
		t.Errorf("got %q", m.statusMsg)
	}
	m.handleShellExit(shellExitMsg{name: "alpha", err: errors.New(`OCI runtime exec failed: exec: "sh": executable file not found`)})
	if !strings.Contains(m.statusMsg, "failed") || !strings.Contains(m.statusMsg, "executable file not found") {
		t.Errorf("got %q", m.statusMsg)
	}
}

func TestShellCommandBannerAndError(t *testing.T) {
	var out bytes.Buffer
	sc := &shellCommand{
		name: "alpha",
		cmd:  exec.Command("sh", "-c", `echo 'OCI runtime exec failed: exec: "sh": executable file not found' >&2; exit 126`),
	}
	sc.SetStdin(strings.NewReader(""))
	sc.SetStdout(&out)
	sc.SetStderr(io.Discard)
	err := sc.Run()
	if !strings.Contains(out.String(), "Entering alpha") || !strings.Contains(out.String(), "exit") {
		t.Errorf("banner missing: %q", out.String())
	}
	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Errorf("err = %v", err)
	}
}

func TestDetectTerminal(t *testing.T) {
	found := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, x := range names {
				if x == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", exec.ErrNotFound
		}
	}
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	argv := []string{"sh", "-c", "x"}
	cases := []struct {
		name  string
		env   func(string) string
		path  func(string) (string, error)
		want  string // first word of the launched command line; "" = none
		title bool
		procs []string // ancestor process names, nearest first
	}{
		{"process tree wins over $TERM", env("TERM", "xterm-256color", "WAYLAND_DISPLAY", "w"), found("kitty", "foot"),
			"foot", true, []string{"bash", "claude", "bash", "foot", "Hyprland"}},
		{"gnome-terminal via process", env("TERM", "xterm-256color", "DISPLAY", ":0"), found("kitty", "gnome-terminal"),
			"gnome-terminal", true, []string{"zsh", "gnome-terminal-server", "systemd"}},
		{"process not installed falls through", env("TERM", "xterm-kitty", "DISPLAY", ":0"), found("kitty"),
			"kitty", true, []string{"bash", "xterm"}},
		{"override", env("DOCKLENS_TERMINAL", "alacritty -e", "WAYLAND_DISPLAY", "w"), found(), "alacritty", false, nil},
		{"tmux", env("TMUX", "/tmp/t"), found(), "tmux", true, nil},
		{"current foot", env("TERM", "foot", "WAYLAND_DISPLAY", "w"), found("kitty", "foot"), "foot", true, nil},
		{"current kitty", env("TERM", "xterm-kitty", "DISPLAY", ":0"), found("kitty", "foot"), "kitty", true, nil},
		{"$TERMINAL", env("TERMINAL", "foot", "DISPLAY", ":0"), found(), "foot", true, nil},
		{"PATH search", env("TERM", "xterm-256color", "DISPLAY", ":0"), found("konsole"), "konsole", false, nil},
		{"ssh: no window", env("SSH_CONNECTION", "1 2 3 4", "DISPLAY", ":0"), found("kitty"), "", false, nil},
		{"no gui", env("TERM", "linux"), found("kitty"), "", false, nil},
	}
	for _, c := range cases {
		tm, ok := detectTerminal(c.env, c.path, c.procs)
		if c.want == "" {
			if ok {
				t.Errorf("%s: expected no terminal, got %s", c.name, tm.name)
			}
			continue
		}
		if !ok {
			t.Errorf("%s: no terminal found", c.name)
			continue
		}
		line := tm.args("docklens: web", argv)
		if line[0] != c.want || strings.Join(line[len(line)-3:], " ") != "sh -c x" {
			t.Errorf("%s: command line %q", c.name, line)
		}
		if c.title && !strings.Contains(strings.Join(line, " "), "docklens: web") {
			t.Errorf("%s: missing window title in %q", c.name, line)
		}
	}
}

func TestWindowShellScriptRuns(t *testing.T) {
	// Use a stand-in "docker" that prints its args, to check the quoting.
	script := windowShellScript("echo", docker.CLIConfig{}, "abc123", "web")
	out, err := exec.Command("sh", "-c", script).Output()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "Shell in web") || !strings.Contains(s, "exec -it abc123 sh -c "+shellScript) {
		t.Errorf("unexpected output: %q", s)
	}
}
