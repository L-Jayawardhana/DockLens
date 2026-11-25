package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

// Opening a container shell in a *new* terminal window keeps DockLens on
// screen. We have to guess which terminal emulator to launch; detection order:
//
//  1. $DOCKLENS_TERMINAL — a command prefix, e.g. "kitty" or "alacritty -e"
//  2. tmux, when DockLens runs inside it (new tmux window)
//  3. the terminal DockLens is running in, found by walking up the parent
//     processes (shell → … → foot); this is the reliable way, since many
//     emulators report a generic $TERM like xterm-256color
//  4. the same, guessed from $TERM / $TERM_PROGRAM
//  5. $TERMINAL (convention: takes -e)
//  6. the first known emulator found on $PATH
//
// With no graphical session (e.g. over SSH) there is no window to open, and
// the caller falls back to running the shell in place.

// terminal knows how to run argv in a new window titled title.
type terminal struct {
	name string
	args func(title string, argv []string) []string // full command line

	// appleScript terminals (macOS) are driven through osascript, which exits
	// once the window is open and fails if macOS denies the automation request.
	appleScript bool
}

// goos is a variable so tests can check the macOS paths elsewhere.
var goos = runtime.GOOS

// errNoWindow means there is nowhere to open a window (e.g. over SSH).
var errNoWindow = errors.New("no graphical terminal found")

var (
	macTerminalApp = terminal{name: "Terminal", args: macTerminal, appleScript: true}
	macITerm       = terminal{name: "iTerm", args: iTerm, appleScript: true}
	macGhostty     = terminal{name: "Ghostty", args: ghosttyMac, appleScript: true}
)

func prefix(p ...string) func(string, []string) []string {
	return func(_ string, argv []string) []string { return append(append([]string(nil), p...), argv...) }
}

func titled(build func(title string) []string) func(string, []string) []string {
	return func(title string, argv []string) []string { return append(build(title), argv...) }
}

// knownTerminals in PATH-search order. Each entry is the program name and how
// to pass a window title and the command to run.
var knownTerminals = []terminal{
	{name: "kitty", args: titled(func(t string) []string { return []string{"kitty", "--title", t} })},
	{name: "foot", args: titled(func(t string) []string { return []string{"foot", "--title", t} })},
	{name: "alacritty", args: titled(func(t string) []string { return []string{"alacritty", "--title", t, "-e"} })},
	{name: "wezterm", args: prefix("wezterm", "start", "--")},
	{name: "ghostty", args: titled(func(t string) []string { return []string{"ghostty", "--title=" + t, "-e"} })},
	{name: "gnome-terminal", args: titled(func(t string) []string { return []string{"gnome-terminal", "--title=" + t, "--"} })},
	{name: "konsole", args: prefix("konsole", "-e")},
	{name: "xfce4-terminal", args: titled(func(t string) []string { return []string{"xfce4-terminal", "--title=" + t, "-x"} })},
	{name: "tilix", args: prefix("tilix", "-e")},
	{name: "xterm", args: titled(func(t string) []string { return []string{"xterm", "-T", t, "-e"} })},
}

func knownTerminal(name string) (terminal, bool) {
	for _, t := range knownTerminals {
		if t.name == name {
			return t, true
		}
	}
	return terminal{}, false
}

// processTerminals maps an emulator's process name to its knownTerminals entry
// (or "Terminal" / "iTerm" for the macOS apps).
var processTerminals = map[string]string{
	"kitty": "kitty", "foot": "foot", "footclient": "foot",
	"alacritty": "alacritty", "wezterm-gui": "wezterm", "wezterm": "wezterm",
	"ghostty": "ghostty", "gnome-terminal-server": "gnome-terminal", "gnome-terminal": "gnome-terminal",
	"konsole": "konsole", "xfce4-terminal": "xfce4-terminal", "tilix": "tilix", "xterm": "xterm",
	"Terminal": "Terminal", "iTerm2": "iTerm",
}

// terminalFromProcesses returns the first known emulator among the ancestor
// process names (nearest first).
func terminalFromProcesses(ancestors []string) string {
	for _, name := range ancestors {
		if t, ok := processTerminals[name]; ok {
			return t
		}
	}
	return ""
}

// ancestorNames lists the names of this process's ancestors, nearest first.
func ancestorNames() []string {
	var names []string
	pid := os.Getppid()
	for i := 0; i < 32 && pid > 1; i++ {
		name, ppid, ok := processInfo(pid)
		if !ok {
			break
		}
		names = append(names, name)
		pid = ppid
	}
	return names
}

// processInfo returns a process's name and parent PID: from /proc on Linux,
// from ps elsewhere (macOS).
func processInfo(pid int) (string, int, bool) {
	if goos == "linux" {
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return "", 0, false
		}
		// Format: pid (comm) state ppid ...; comm may contain spaces/parens.
		s := string(stat)
		open, end := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if open < 0 || end < open {
			return "", 0, false
		}
		fields := strings.Fields(s[end+1:])
		if len(fields) < 2 {
			return "", 0, false
		}
		ppid, err := strconv.Atoi(fields[1])
		return s[open+1 : end], ppid, err == nil
	}
	out, err := exec.Command("ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return "", 0, false
	}
	ppidStr, comm, ok := strings.Cut(strings.TrimSpace(string(out)), " ")
	ppid, err := strconv.Atoi(strings.TrimSpace(ppidStr))
	if !ok || err != nil {
		return "", 0, false
	}
	// macOS prints the executable path, e.g. /Applications/iTerm.app/Contents/MacOS/iTerm2
	return filepath.Base(strings.TrimSpace(comm)), ppid, true
}

// currentTerminal maps $TERM / $TERM_PROGRAM to the emulator DockLens runs in.
func currentTerminal(env func(string) string) string {
	switch term, prog := env("TERM"), env("TERM_PROGRAM"); {
	case term == "foot" || strings.HasPrefix(term, "foot-"):
		return "foot"
	case term == "xterm-kitty":
		return "kitty"
	case term == "alacritty":
		return "alacritty"
	case term == "xterm-ghostty" || prog == "ghostty":
		return "ghostty"
	case prog == "WezTerm":
		return "wezterm"
	case prog == "Apple_Terminal":
		return "Terminal"
	case prog == "iTerm.app":
		return "iTerm"
	}
	return ""
}

func hasGUI(env func(string) string) bool {
	if env("SSH_CONNECTION") != "" || env("SSH_TTY") != "" {
		return false
	}
	if goos == "darwin" {
		return true
	}
	return env("DISPLAY") != "" || env("WAYLAND_DISPLAY") != ""
}

// detectTerminal picks how to open a new window, or ok=false if we can't.
// ancestors are the parent process names, nearest first (see ancestorNames).
func detectTerminal(env func(string) string, lookPath func(string) (string, error), ancestors []string) (terminal, bool) {
	if custom := strings.Fields(env("DOCKLENS_TERMINAL")); len(custom) > 0 {
		if goos == "darwin" && len(custom) == 1 {
			switch strings.ToLower(custom[0]) {
			case "terminal":
				return macTerminalApp, true
			case "iterm", "iterm2":
				return macITerm, true
			case "ghostty":
				return macGhostty, true
			}
		}
		return terminal{name: custom[0], args: prefix(custom...)}, true
	}
	if env("TMUX") != "" {
		return terminal{name: "tmux", args: titled(func(t string) []string {
			return []string{"tmux", "new-window", "-n", t}
		})}, true
	}
	if !hasGUI(env) {
		return terminal{}, false
	}

	// The terminal the user is running DockLens in: process tree, then $TERM.
	for _, name := range []string{terminalFromProcesses(ancestors), currentTerminal(env)} {
		switch {
		case name == "":
			continue
		case name == "Terminal":
			return macTerminalApp, true
		case name == "iTerm":
			return macITerm, true
		case name == "ghostty" && goos == "darwin":
			return macGhostty, true // its command can't open windows on macOS
		}
		if t, ok := knownTerminal(name); ok {
			if _, err := lookPath(t.name); err == nil {
				return t, true
			}
		}
	}
	if goos == "darwin" {
		return macTerminalApp, true
	}

	if custom := strings.Fields(env("TERMINAL")); len(custom) > 0 {
		if t, ok := knownTerminal(custom[0]); ok && len(custom) == 1 {
			return t, true // use the right flags for a known emulator
		}
		return terminal{name: custom[0], args: prefix(append(custom, "-e")...)}, true
	}
	for _, t := range knownTerminals {
		if _, err := lookPath(t.name); err == nil {
			return t, true
		}
	}
	return terminal{}, false
}

// lookTerminal finds a terminal's program on $PATH or, on macOS, inside its
// application bundle, since those apps usually don't add themselves to $PATH.
func lookTerminal(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err == nil || goos != "darwin" {
		return path, err
	}
	bundle := map[string]string{"kitty": "kitty", "alacritty": "Alacritty", "wezterm": "WezTerm"}[name]
	if bundle == "" {
		return "", err
	}
	home, _ := os.UserHomeDir()
	for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
		if p, e := exec.LookPath(filepath.Join(dir, bundle+".app", "Contents", "MacOS", name)); e == nil {
			return p, nil
		}
	}
	return "", err
}

// macTerminal runs argv in a new Terminal.app window via AppleScript. The
// command is typed into the user's shell; exec makes it replace that shell.
func macTerminal(_ string, argv []string) []string {
	return []string{"osascript",
		"-e", `tell application "Terminal" to do script ` + appleScriptString("exec "+shellJoin(argv)),
		"-e", `tell application "Terminal" to activate`}
}

// iTerm runs argv in a new iTerm2 window via AppleScript.
func iTerm(_ string, argv []string) []string {
	return []string{"osascript",
		"-e", `tell application "iTerm" to create window with default profile command ` + appleScriptString(shellJoin(argv))}
}

// ghosttyMac runs argv in a new Ghostty window. AppleScript support needs
// Ghostty 1.3; older versions make osascript fail. The command is typed into
// the shell, because Ghostty keeps windows with a "command" open after exit.
func ghosttyMac(_ string, argv []string) []string {
	return []string{"osascript",
		"-e", `tell application "Ghostty"`,
		"-e", `set cfg to new surface configuration`,
		"-e", `set initial input of cfg to ` + appleScriptString("exec "+shellJoin(argv)) + ` & linefeed`,
		"-e", `new window with configuration cfg`,
		"-e", `activate`,
		"-e", `end tell`}
}

func appleScriptString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// shellJoin builds a command line from argv, quoting only where needed: each
// app parses the result with its own rules, so the plainer the better.
func shellJoin(argv []string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		if a != "" && strings.Trim(a, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+=:@%,") == "" {
			words[i] = a
		} else {
			words[i] = shellQuote(a)
		}
	}
	return strings.Join(words, " ")
}

// windowShellScript is the host script run inside the new window: a banner,
// then docker exec. If docker itself fails (exit 125-127: no shell, container
// gone…), the window waits for Enter so the error can be read.
func windowShellScript(dockerPath string, cli docker.CLIConfig, containerID, name string) string {
	// A new window doesn't inherit DockLens's environment, so the docker
	// connection settings are passed explicitly.
	argv := append([]string{"env"}, cli.Env...)
	argv = append(append(argv, dockerPath), cli.Args...)
	argv = append(argv, "exec", "-it", containerID, "sh", "-c", shellScript)
	return fmt.Sprintf(`printf '\n  \033[1;36mShell in %%s\033[0m  \033[90m(type exit to close)\033[0m\n\n' %s; `+
		`%s; rc=$?; if [ "$rc" -ge 125 ]; then `+
		`printf '\n\033[31mCould not open a shell (exit %%s).\033[0m Press Enter to close. ' "$rc"; read _; fi`,
		shellQuote(name), shellJoin(argv))
}

// writeWindowScript saves script to a temporary file that deletes itself when
// run. AppleScript terminals get this short path to run instead of the script
// itself, which would have to survive several layers of quoting.
func writeWindowScript(script string) (string, error) {
	f, err := os.CreateTemp("", "docklens-*.sh")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString("rm -f -- \"$0\"\n" + script + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// launchShellWindow opens a new terminal window running script. It returns the
// terminal's name, or an error if no window could be opened.
func launchShellWindow(title, script string) (string, error) {
	t, ok := detectTerminal(os.Getenv, lookTerminal, ancestorNames())
	if !ok {
		return "", errNoWindow
	}
	err := openWindow(t, title, script)
	if err != nil && t.name == macGhostty.name {
		t = macTerminalApp
		err = openWindow(t, title, script)
	}
	return t.name, err
}

func openWindow(t terminal, title, script string) error {
	argv := []string{"sh", "-c", script}
	// A terminal that is still running after a moment opened its window;
	// osascript instead always finishes, possibly after a permission dialog.
	wait := time.Second
	if t.appleScript {
		path, err := writeWindowScript(script)
		if err != nil {
			return err
		}
		argv = []string{"/bin/sh", path}
		wait = 150 * time.Second // AppleScript itself gives up after 120
	}
	line := t.args(title, argv)
	if path, err := lookTerminal(line[0]); err == nil {
		line[0] = path
	}
	cmd := exec.Command(line[0], line[1:]...)
	if !t.appleScript {
		detach(cmd)
	}
	running, err := startWindow(cmd, wait)
	if err == nil && running && t.appleScript {
		cmd.Process.Kill()
		err = errors.New("timed out waiting for macOS to allow it")
	}
	if err != nil {
		if t.appleScript {
			os.Remove(argv[1])
		}
		return fmt.Errorf("%s: %w", t.name, err)
	}
	return nil
}

// startWindow starts cmd and watches it for up to wait. It returns an error if
// cmd failed in that time, and otherwise whether cmd is still running.
func startWindow(cmd *exec.Cmd, wait time.Duration) (running bool, err error) {
	// Collect errors in a file rather than a pipe: a pipe would break when
	// DockLens quits, and could take the still open window down with it.
	stderr, err := os.CreateTemp("", "docklens-*.err")
	if err != nil {
		return false, err
	}
	defer os.Remove(stderr.Name())
	defer stderr.Close()
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return false, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }() // also reaps the process once the window closes
	select {
	case err := <-done:
		if err != nil {
			out, _ := os.ReadFile(stderr.Name())
			if msg := lastLine(string(out)); msg != "" {
				return false, errors.New(msg)
			}
		}
		return false, err
	case <-time.After(wait):
		return true, nil
	}
}
