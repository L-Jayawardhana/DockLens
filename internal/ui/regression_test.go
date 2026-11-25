package ui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

func TestViewFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{60, 20}, {80, 24}, {100, 30}, {160, 50}} {
		m := newTestModel(composeFake())
		m.width, m.height = size[0], size[1]
		check := func(what string, m Model) {
			t.Helper()
			v := m.View()
			if w, h := lipgloss.Width(v), lipgloss.Height(v); w > m.width || h > m.height {
				t.Errorf("%s at %v: view is %dx%d", what, size, w, h)
			}
		}
		for _, tab := range []string{"1", "2", "3", "4", "5"} {
			check("tab "+tab, press(m, tab))
		}
		check("container", press(m, "j"))
		if size[0] >= 80 {
			check("help", press(m, "?"))
		}
	}
}

func TestLogsVisibleAt80x24(t *testing.T) {
	m := newTestModel(&fakeDocker{containers: []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusRunning}}})
	m.width, m.height = 80, 24
	if v := ansi.Strip(m.View()); !strings.Contains(v, "hello from fake") || !strings.Contains(v, "[f] pause") {
		t.Errorf("logs or key hints missing:\n%s", v)
	}
}

func TestHelpScrollsWhenTooTall(t *testing.T) {
	m := newTestModel(&fakeDocker{})
	m.width, m.height = 80, 24
	m = press(m, "?")
	if v := m.View(); !strings.Contains(v, "Keyboard Reference") || strings.Contains(v, "ctrl+c") {
		t.Error("help should start at the top")
	}
	for i := 0; i < 50; i++ {
		m = press(m, "j")
	}
	if !m.showHelp || !strings.Contains(m.View(), "ctrl+c") {
		t.Error("help should scroll to its last line")
	}
	if m = press(m, "x"); m.showHelp {
		t.Error("other keys should close the help")
	}
}

// hungDocker answers the container list but nothing after it.
type hungDocker struct{ *fakeDocker }

func (hungDocker) DiskUsage(ctx context.Context) (docker.DiskUsage, error) {
	<-ctx.Done()
	return docker.DiskUsage{}, ctx.Err()
}
func (hungDocker) Images(ctx context.Context) ([]docker.Image, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("no deadline")
	}
	return nil, errors.New("timed out")
}

func TestSlowDaemonDoesNotBlockContainers(t *testing.T) {
	m := New(hungDocker{composeFake()}, "dev", nil)
	m.images = []docker.Image{{ID: "old"}}
	msg, ok := m.fetchData(nil)().(dataMsg) // must return although DiskUsage hangs
	if !ok || len(msg.containers) == 0 {
		t.Fatalf("containers not delivered: %+v", msg)
	}
	if len(msg.images) != 1 {
		t.Error("a failed list should keep its last known data")
	}
}

func TestStaleRefreshKeepsPendingBadge(t *testing.T) {
	running := []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusRunning}, {ID: "b2", Name: "beta", Status: docker.StatusRunning}}
	stopped := []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusStopped}, running[1]}
	m := newTestModel(&fakeDocker{containers: running})
	update := func(msg tea.Msg) {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	m.pending["a1"], m.pending["b2"] = "stopping", "restarting"
	m.fetching = true // a refresh is running when the stop finishes
	update(actionDoneMsg{status: "stop alpha ✓", ids: []string{"a1"}})
	update(dataMsg{containers: running}) // its data predates the stop
	if m.pending["a1"] == "" || !m.fetching {
		t.Fatal("old data should not settle the action, and another refresh should follow")
	}
	update(dataMsg{containers: stopped})
	if m.pending["a1"] != "" {
		t.Error("fresh data should clear the badge")
	}
	if m.pending["b2"] == "" {
		t.Error("another container's action is still running")
	}
}

func TestLogsReconnectAfterQuickRestart(t *testing.T) {
	cs := []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusRunning}}
	for _, c := range []struct {
		name          string
		err           error
		paused, retry bool
	}{
		{"ended", nil, false, true},
		{"paused", nil, true, false},
		{"unreadable", errors.New("logging driver does not support reading"), false, false},
	} {
		m := newTestModel(&fakeDocker{containers: cs})
		m.logPaused = c.paused
		gen := m.logStream.gen
		if c.err != nil {
			m.logStream.gotLines = false // an unreadable log never delivers any
		}
		m.handleLogEnd(logEndMsg{gen: gen, err: c.err})
		next, _ := m.Update(dataMsg{containers: cs}) // running before and after
		if got := next.(Model).logStream.gen != gen; got != c.retry {
			t.Errorf("%s: reconnected = %v; want %v", c.name, got, c.retry)
		}
	}
}

func TestSanitizeLine(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                       "plain",
		"\x1b[31mred\x1b[0m":          "red",
		"\x1b[2J\x1b[Hcleared":        "cleared",
		"10%\r20%\r":                  "20%",
		"a\tb":                        "a    b",
		"bell\a\b":                    "bell",
		"RUN one\n  two":              "RUN one   two",
		"\x1b]0;title\x07after title": "after title",
	} {
		if got := sanitizeLine(in); got != want {
			t.Errorf("sanitizeLine(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestVolumeSizesFromDiskUsage(t *testing.T) {
	m := newTestModel(&fakeDocker{})
	m.volumes = []docker.Volume{{Name: "data", Size: -1}, {Name: "new", Size: -1}}
	next, _ := m.Update(diskUsageMsg{usage: docker.DiskUsage{VolumeSizes: map[string]int64{"data": 2048}}})
	m = next.(Model)
	if m.volumes[0].Size != 2048 || m.volumes[1].Size != -1 {
		t.Errorf("got %+v", m.volumes)
	}
}

func TestContainerTerm(t *testing.T) {
	for in, want := range map[string]string{
		"xterm-kitty": "xterm-256color", "xterm-ghostty": "xterm-256color", "screen": "screen", "": "",
	} {
		if got := containerTerm(in); got != want {
			t.Errorf("containerTerm(%q) = %q; want %q", in, got, want)
		}
	}
}

func TestDetectTerminalMacOS(t *testing.T) {
	goos = "darwin"
	defer func() { goos = "linux" }()
	installed := func(names string) func(string) (string, error) {
		return func(n string) (string, error) {
			if strings.Contains(names, n) {
				return "/x/" + n, nil
			}
			return "", exec.ErrNotFound
		}
	}
	for _, c := range []struct{ program, proc, installed, want string }{
		{"Apple_Terminal", "Terminal", "", "Terminal"},
		{"iTerm.app", "iTermServer-3.5.0", "", "iTerm"},
		{"ghostty", "ghostty", "ghostty", "Ghostty"},
		{"", "kitty", "kitty", "kitty"},
		{"vscode", "Electron", "", "Terminal"},
	} {
		env := func(k string) string { return map[string]string{"TERM_PROGRAM": c.program}[k] }
		tm, ok := detectTerminal(env, installed(c.installed), []string{"zsh", "login", c.proc})
		if !ok || tm.name != c.want {
			t.Errorf("%s: got %q %v; want %s", c.program, tm.name, ok, c.want)
		}
	}
}

func TestTerminalOverrideMacOS(t *testing.T) {
	goos = "darwin"
	defer func() { goos = "linux" }()
	for value, want := range map[string]string{"iTerm": "iTerm", "terminal": "Terminal", "ghostty": "Ghostty", "alacritty -e": "alacritty"} {
		env := func(k string) string { return map[string]string{"DOCKLENS_TERMINAL": value}[k] }
		if tm, _ := detectTerminal(env, exec.LookPath, nil); tm.name != want {
			t.Errorf("%q: got %s", value, tm.name)
		}
	}
}

func TestAppleScriptCommandIsPlain(t *testing.T) {
	path, err := writeWindowScript(windowShellScript("echo", docker.CLIConfig{
		Args: []string{"--context", "colima"}, Env: []string{"DOCKER_CONFIG=/a b"},
	}, "abc123", "web"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	for _, tm := range []terminal{macTerminalApp, macITerm, macGhostty} {
		line := strings.Join(tm.args("title", []string{"/bin/sh", path}), "\n")
		if !strings.Contains(line, "/bin/sh "+path+`"`) {
			t.Errorf("%s: %q", tm.name, line)
		}
	}
	out, err := exec.Command("/bin/sh", path).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--context colima exec -it abc123") {
		t.Errorf("script: %v %q", err, out)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("the script should delete itself")
	}
}

func TestStartWindowReportsFailure(t *testing.T) {
	_, err := startWindow(exec.Command("sh", "-c", "echo 'Not authorized to send Apple events' >&2; exit 1"), 5*time.Second)
	if err == nil || !strings.Contains(err.Error(), "Not authorized") {
		t.Errorf("err = %v", err)
	}
	if running, err := startWindow(exec.Command("sleep", "1"), 10*time.Millisecond); err != nil || !running {
		t.Errorf("a window that stays open is a success, got %v", err)
	}
}

func TestMenuClosesWhenItsItemDisappears(t *testing.T) {
	f := &fakeDocker{containers: []docker.Container{
		{ID: "a1", Name: "alpha", Status: docker.StatusRunning},
		{ID: "b2", Name: "beta", Status: docker.StatusRunning},
	}}
	m := newTestModel(f)
	m = press(m, " ")
	next, _ := m.Update(dataMsg{containers: f.containers[1:]})
	if m = next.(Model); m.showContextMenu {
		t.Error("the menu would now act on beta")
	}

	// The same item at another position keeps the menu open and selected.
	m = newTestModel(f)
	m = press(m, " ")
	next, _ = m.Update(dataMsg{containers: []docker.Container{f.containers[1], f.containers[0]}})
	if m = next.(Model); !m.showContextMenu || m.containers[m.selectedIndex].ID != "a1" {
		t.Error("the menu should stay on alpha")
	}
}

func TestSelectionFollowsImage(t *testing.T) {
	m := newTestModel(&fakeDocker{images: []docker.Image{{ID: "one"}, {ID: "two"}}})
	m = press(press(m, "2"), "j")
	next, _ := m.Update(dataMsg{images: []docker.Image{{ID: "zero"}, {ID: "one"}, {ID: "two"}}})
	if m = next.(Model); m.images[m.selectedIndex].ID != "two" {
		t.Errorf("selected %s", m.images[m.selectedIndex].ID)
	}
}

func TestConnectionErrorStaysVisible(t *testing.T) {
	m := New(nil, "dev", errors.New(`docker context "colima" not found`))
	next, _ := m.Update(m.fetchData(nil)())
	if m = next.(Model); !strings.Contains(m.lastErr, "colima") {
		t.Errorf("lastErr = %q", m.lastErr)
	}
}

func TestAnySizeRenders(t *testing.T) {
	m := newTestModel(composeFake())
	m.lastErr = "first line\nsecond line"
	menu, confirm := m, m
	menu.showContextMenu = true
	confirm.confirm = &confirmAction{prompt: strings.Repeat("long ", 40)}
	welcome := m
	welcome.showLogo = true
	for _, w := range []int{1, 13, 39, 40, 60, 80, 141} {
		for _, h := range []int{1, 6, 12, 16, 24, 40} {
			for _, m := range []Model{m, menu, confirm, welcome} {
				m.width, m.height = w, h
				if v := m.View(); lipgloss.Width(v) > w || lipgloss.Height(v) > h {
					t.Errorf("%dx%d: view is %dx%d", w, h, lipgloss.Width(v), lipgloss.Height(v))
				}
			}
		}
	}
}

func TestConfirmShowsKeys(t *testing.T) {
	m := newTestModel(composeFake())
	m.width, m.height = 80, 24
	m.confirm = &confirmAction{prompt: "Remove volume " + strings.Repeat("x", 64) + "?"}
	if v := ansi.Strip(m.View()); !strings.Contains(v, "yes  other keys: no") {
		t.Errorf("no way to answer:\n%s", v)
	}
}

func TestOverlappingActions(t *testing.T) {
	f := &fakeDocker{containers: []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusRunning}}}
	m := newTestModel(f)
	m.markPending([]string{"a1"}, "stopping")
	if next, cmd := m.runMenuAction("Restart"); cmd != nil || !strings.Contains(next.(Model).statusMsg, "busy") {
		t.Error("restart should wait for the stop")
	}
	m.markPending([]string{"a1"}, "killing") // allowed: overtakes the stop
	finish := func() {
		next, _ := m.Update(actionDoneMsg{ids: []string{"a1"}})
		next, _ = next.(Model).Update(dataMsg{containers: f.containers})
		m = next.(Model)
	}
	if finish(); m.pending["a1"] == "" {
		t.Error("one action is still running")
	}
	m.fetching = false
	if finish(); m.pending["a1"] != "" {
		t.Error("both actions are done")
	}
}

func TestCtrlCQuitsFromOverlays(t *testing.T) {
	m := newTestModel(composeFake())
	m.showHelp = true
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c ignored")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c should quit")
	}
}

func TestBrokenStreamReconnects(t *testing.T) {
	cs := []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusRunning}}
	m := newTestModel(&fakeDocker{containers: cs})
	gen := m.logStream.gen
	m.handleLogLines(logLinesMsg{gen: gen, lines: []docker.LogLine{{Text: "x"}}})
	m.handleLogEnd(logEndMsg{gen: gen, err: errors.New("unexpected EOF")})
	next, _ := m.Update(dataMsg{containers: cs})
	if next.(Model).logStream.gen == gen {
		t.Error("a stream that broke after delivering lines should reconnect")
	}
}
