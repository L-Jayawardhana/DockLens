package ui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

// A container shell is `docker exec -it` (the docker CLI does TTY raw mode,
// resizing and signals properly). By default it opens in a new terminal window
// (see terminal.go) so DockLens stays visible; otherwise, or with E, Bubble Tea
// suspends the TUI, hands this terminal to the shell, and restores it after.

// Prefer bash, fall back to sh: many images (alpine, distroless-ish) lack bash.
const shellScript = `if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi`

type shellExitMsg struct {
	name string
	err  error
}

// shellWindowMsg reports the attempt to open a shell in a new window.
type shellWindowMsg struct {
	container docker.Container
	terminal  string
	err       error
}

// containerTerm picks the TERM to use inside a container. Most images only
// ship descriptions of common terminals; with an unknown one such as
// xterm-kitty or xterm-ghostty, clear, less and line editing break.
func containerTerm(term string) string {
	switch term {
	case "", "dumb", "linux", "vt100", "xterm", "xterm-color", "xterm-256color",
		"screen", "screen-256color", "tmux", "tmux-256color":
		return term
	}
	return "xterm-256color"
}

// shellArgs returns the docker CLI arguments that open an interactive shell.
func shellArgs(cli docker.CLIConfig, containerID, term string) []string {
	args := append(append([]string(nil), cli.Args...), "exec", "-it")
	if term = containerTerm(term); term != "" {
		args = append(args, "-e", "TERM="+term) // colors, clear, line editing
	}
	return append(args, containerID, "sh", "-c", shellScript)
}

// shellCommand implements tea.ExecCommand: it prints an "entering" banner,
// then runs docker exec attached to the terminal. It keeps the CLI's stderr
// so an error (e.g. no shell in the image) can be shown after returning.
type shellCommand struct {
	name   string
	cmd    *exec.Cmd
	stdout io.Writer
	stderr bytes.Buffer
}

func (s *shellCommand) SetStdin(r io.Reader) { s.cmd.Stdin = r }
func (s *shellCommand) SetStdout(w io.Writer) {
	s.stdout = w
	s.cmd.Stdout = w
}
func (s *shellCommand) SetStderr(w io.Writer) { s.cmd.Stderr = io.MultiWriter(w, &s.stderr) }

// clearScreen homes the cursor and clears the visible screen (not scrollback),
// so repeated shells don't pile up below each other.
const clearScreen = "\x1b[H\x1b[2J"

func (s *shellCommand) Run() error {
	if s.stdout != nil {
		fmt.Fprintf(s.stdout, clearScreen+"\n  \x1b[1;36m⮕ Entering %s…\x1b[0m\n  \x1b[90mType 'exit' or press Ctrl-D to return to DockLens.\x1b[0m\n\n", s.name)
	}
	err := s.cmd.Run()
	if s.stdout != nil {
		fmt.Fprint(s.stdout, clearScreen)
	}
	if err != nil {
		if msg := lastLine(s.stderr.String()); msg != "" {
			return errors.New(msg)
		}
	}
	return err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// openShell opens a shell in the container: in a new terminal window when
// newWindow is set and one can be opened, otherwise in this terminal.
func (m Model) openShell(c docker.Container, newWindow bool) (tea.Model, tea.Cmd) {
	switch c.Status {
	case docker.StatusRunning:
	case docker.StatusPaused:
		m.statusMsg = c.Name + " is paused — unpause it to open a shell"
		return m, nil
	default:
		m.statusMsg = c.Name + " is not running — start it first ([s])"
		return m, nil
	}
	dockerPath, err := exec.LookPath("docker")
	if err != nil {
		m.statusMsg = "Opening a shell needs the docker CLI on your PATH"
		return m, nil
	}
	if !newWindow {
		return m.openShellHere(c, dockerPath)
	}
	// In the background: finding the terminal runs a few commands, and macOS
	// may first ask the user for permission.
	m.statusMsg = "Opening a shell in " + c.Name + "..."
	cli := m.cli.CLI()
	return m, func() tea.Msg {
		term, err := launchShellWindow("docklens: "+c.Name, windowShellScript(dockerPath, cli, c.ID, c.Name))
		return shellWindowMsg{container: c, terminal: term, err: err}
	}
}

// openShellHere suspends the TUI and runs the shell in this terminal.
func (m Model) openShellHere(c docker.Container, dockerPath string) (tea.Model, tea.Cmd) {
	sc := &shellCommand{
		name: c.Name,
		cmd:  exec.Command(dockerPath, shellArgs(m.cli.CLI(), c.ID, os.Getenv("TERM"))...),
	}
	m.statusMsg = "Entering " + c.Name + "..."
	return m, tea.Exec(sc, func(err error) tea.Msg {
		return shellExitMsg{name: c.Name, err: err}
	})
}

func (m Model) handleShellWindow(msg shellWindowMsg) (tea.Model, tea.Cmd) {
	switch {
	case msg.err == nil:
		m.statusMsg = fmt.Sprintf("Opened a shell in %s in a new %s window", msg.container.Name, msg.terminal)
	case errors.Is(msg.err, errNoWindow):
		// No window possible (e.g. over SSH): use this terminal instead.
		return m.openShell(msg.container, false)
	default:
		m.statusMsg = fmt.Sprintf("No new window, press E to use this one (%v)", msg.err)
	}
	return m, nil
}

func (m *Model) handleShellExit(msg shellExitMsg) tea.Cmd {
	var exitErr *exec.ExitError
	switch {
	case msg.err == nil:
		m.statusMsg = "Left " + msg.name
	case errors.As(msg.err, &exitErr):
		// The shell's own exit status (e.g. the last command failed); not a DockLens error.
		m.statusMsg = fmt.Sprintf("Left %s (exit code %d)", msg.name, exitErr.ExitCode())
	default:
		m.statusMsg = fmt.Sprintf("Shell in %s failed: %v", msg.name, msg.err)
	}
	return m.refreshAfterChange()
}
