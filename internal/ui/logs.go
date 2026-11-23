package ui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

const (
	logTailLines   = "200" // history loaded when a stream starts
	logBufferLimit = 2000  // lines kept in memory per stream
)

// logStream follows one container's logs in a background goroutine and
// delivers them to Update as logLinesMsg batches.
type logStream struct {
	id     string
	gen    int
	cancel context.CancelFunc
	ch     chan tea.Msg

	gotLines bool // delivered at least one line
	ended    bool
	err      error
}

type logLinesMsg struct {
	gen   int
	lines []docker.LogLine
}

type logEndMsg struct {
	gen int
	err error
}

// wait returns a command that blocks until the stream's next message.
func (s *logStream) wait() tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-s.ch
		if !ok {
			return nil
		}
		return msg
	}
}

func startLogStream(cli Docker, id string, gen int) *logStream {
	ctx, cancel := context.WithCancel(context.Background())
	s := &logStream{id: id, gen: gen, cancel: cancel, ch: make(chan tea.Msg)}
	go func() {
		defer close(s.ch)
		// send delivers msg unless the stream was cancelled, so the goroutine
		// never blocks forever once nobody is listening.
		send := func(msg tea.Msg) bool {
			select {
			case s.ch <- msg:
				return true
			case <-ctx.Done():
				return false
			}
		}
		err := cli.FollowLogs(ctx, id, logTailLines, func(lines []docker.LogLine) bool {
			return send(logLinesMsg{gen: gen, lines: lines})
		})
		if ctx.Err() == nil {
			send(logEndMsg{gen: gen, err: err})
		}
	}()
	return s
}

func (m *Model) stopLogStream() {
	if m.logStream != nil {
		m.logStream.cancel()
		m.logStream = nil
	}
	m.logLines = nil
	m.logScrollback = 0
	m.logPaused = false
}

// syncLogStream makes sure the selected container's logs are being followed
// while the Containers tab is open, and that nothing streams otherwise.
// force restarts the stream even for the same container (e.g. after a restart,
// when Docker closes the old stream).
func (m *Model) syncLogStream(force bool) tea.Cmd {
	c, ok := m.selectedContainer()
	if m.cli == nil || !ok {
		m.stopLogStream()
		return nil
	}
	id := c.ID
	if m.logStream != nil && m.logStream.id == id && !force {
		return nil
	}
	m.stopLogStream()
	m.logGen++
	m.logStream = startLogStream(m.cli, id, m.logGen)
	return m.logStream.wait()
}

func (m *Model) handleLogLines(msg logLinesMsg) tea.Cmd {
	if m.logStream == nil || msg.gen != m.logStream.gen {
		return nil // stale batch from a cancelled stream
	}
	m.logStream.gotLines = true
	for _, l := range msg.lines {
		l.Text = sanitizeLine(l.Text)
		m.logLines = append(m.logLines, l)
	}
	if extra := len(m.logLines) - logBufferLimit; extra > 0 {
		m.logLines = append([]docker.LogLine(nil), m.logLines[extra:]...)
	}
	// While paused or scrolled up, keep the same lines on screen as new ones arrive.
	if m.logPaused {
		m.logScrollback += len(msg.lines)
	}
	m.clampLogScroll()
	return m.logStream.wait()
}

func (m *Model) handleLogEnd(msg logEndMsg) {
	if m.logStream == nil || msg.gen != m.logStream.gen {
		return
	}
	m.logStream.ended = true
	m.logStream.err = msg.err
}

func (m *Model) clampLogScroll() {
	if limit := len(m.logLines) - 1; m.logScrollback > limit {
		m.logScrollback = max(limit, 0)
	}
	if m.logScrollback < 0 {
		m.logScrollback = 0
	}
}

// scrollLogs moves the log view by delta lines; positive scrolls up (older).
// Scrolling up pauses following; scrolling back to the bottom resumes it.
func (m *Model) scrollLogs(delta int) {
	m.logScrollback += delta
	m.clampLogScroll()
	m.logPaused = m.logScrollback > 0
}

// toggleLogFollow pauses the view, or jumps back to the newest line and
// resumes following.
func (m *Model) toggleLogFollow() {
	if m.logPaused {
		m.logPaused = false
		m.logScrollback = 0
		return
	}
	m.logPaused = true
}
