package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

func TestLogsVisibleAt80x24(t *testing.T) {
	m := newTestModel(&fakeDocker{containers: []docker.Container{{ID: "a1", Name: "alpha", Status: docker.StatusRunning}}})
	m.width, m.height = 80, 24
	if v := ansi.Strip(m.View()); !strings.Contains(v, "hello from fake") || !strings.Contains(v, "[f] pause") {
		t.Errorf("logs or key hints missing:\n%s", v)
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
