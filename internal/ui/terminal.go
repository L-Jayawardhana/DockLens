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

// windowShellArgv is the host command run inside the new window: a banner,
// then docker exec. If docker itself fails (exit 125-127: no shell, container
// gone…), the window waits for Enter so the error can be read.
func windowShellArgv(dockerPath, containerID, name string) []string {
	banner := fmt.Sprintf("\n  \033[1;36m⮕ Shell in %s\033[0m  \033[90m(type 'exit' to close this window)\033[0m\n\n", name)
	failed := "\n\033[31mCould not open a shell (exit %s).\033[0m Press Enter to close. "
	script := fmt.Sprintf(`printf %s; %s exec -it %s sh -c %s; rc=$?; if [ "$rc" -ge 125 ]; then printf %s "$rc"; read _; fi`,
		shellQuote(banner), shellQuote(dockerPath), shellQuote(containerID), shellQuote(shellScript), shellQuote(failed))
	return []string{"sh", "-c", script}
}

// launchShellWindow opens a new terminal window with a shell in the container.
// It returns the terminal's name, or an error if no window could be opened.
func launchShellWindow(dockerPath, containerID, name string) (string, error) {
	t, ok := detectTerminal(os.Getenv, exec.LookPath, ancestorNames())
	if !ok {
		return "", fmt.Errorf("no graphical terminal found")
	}
	argv := t.args("docklens: "+name, windowShellArgv(dockerPath, containerID, name))
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("starting %s: %w", t.name, err)
	}
	go func() { _ = cmd.Wait() }() // reap the process once the window closes
	return t.name, nil
}
