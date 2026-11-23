// Package ui is the DockLens Bubble Tea application: state, key handling
// and rendering. It talks to Docker only through the Docker interface.
package ui

import (
	"fmt"
	"time"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
	tea "github.com/charmbracelet/bubbletea"
)

type Tab int

const (
	TabContainers Tab = iota
	TabImages
	TabVolumes
	TabNetworks
	TabSystem
	tabCount
)

var tabNames = []string{"  Containers", "  Images", "  Volumes", "  Networks", "  System"}

type Model struct {
	// Layout
	width  int
	height int

	// Navigation
	activeTab     Tab
	selectedIndex int

	// Data
	containers []docker.Container
	images     []docker.Image
	volumes    []docker.Volume
	networks   []docker.Network
	systemInfo docker.SystemInfo
	diskUsage  docker.DiskUsage

	// Docker connection (nil when it could not be created) and app version
	cli     Docker
	version string

	// UI state
	showHelp        bool
	showLogo        bool
	showContextMenu bool
	contextMenuIdx  int
	contextMenuKey  string // item the menu was opened on; see selectionKey
	statusMsg       string
	lastErr         string
	confirm         *confirmAction
	helpScroll      int

	// Data refresh. refetch means an action finished while a fetch was already
	// running: that fetch may carry the old state, so another one must follow.
	fetching     bool
	refetch      bool
	fetchingDisk bool
	refetchDisk  bool
	diskFetched  time.Time

	// Image layer history, keyed by image ID. A present key with a nil value
	// means the fetch is in flight.
	imageHistory map[string][]docker.Layer
	historyErr   map[string]bool // failed to load; try again

	// Containers with a start/stop/restart/kill/remove in flight, keyed by ID,
	// mapped to a label such as "stopping". Once the action finishes its IDs
	// move to settled, and the first refresh started after that clears both,
	// so the badge flips straight to the new state.
	pending  map[string]string
	inFlight map[string]int // actions running per ID (a kill can overtake a stop)
	settled  []string

	// Compose groups collapsed in the Containers list, by project name.
	collapsed map[string]bool

	// Live logs of the selected container (see logs.go). logScrollback is how
	// many lines the view sits above the newest one; 0 means following.
	logStream     *logStream
	logGen        int
	logLines      []docker.LogLine
	logScrollback int
	logPaused     bool
	// Container whose stream must restart once its start/restart finishes,
	// because Docker closes the log stream when a container stops.
	relogOnDone string

	// Scroll state
	detailScrollOffset int
	listScrollOffset   int
}

// New creates the UI model. cli may be nil when Docker is unavailable; connErr
// is then shown in the header.
func New(cli Docker, version string, connErr error) Model {
	m := Model{
		activeTab:    TabContainers,
		showLogo:     true,
		cli:          cli,
		version:      version,
		imageHistory: make(map[string][]docker.Layer),
		historyErr:   make(map[string]bool),
		pending:      make(map[string]string),
		inFlight:     make(map[string]int),
		collapsed:    make(map[string]bool),
		// Init can't change the model, so record the fetches it starts here.
		fetching:     true,
		fetchingDisk: true,
	}
	if connErr != nil {
		m.lastErr = fmt.Sprintf("docker client: %v", connErr)
	}
	return m
}

// confirmAction is a destructive action waiting for the user to press "y".
type confirmAction struct {
	prompt string
	cmd    tea.Cmd

	// Containers to mark as pending once confirmed.
	pendingIDs   []string
	pendingLabel string
}

type tickMsg struct{}

type dataMsg struct {
	containers []docker.Container
	images     []docker.Image
	volumes    []docker.Volume
	networks   []docker.Network
	system     docker.SystemInfo
}

// diskUsageMsg arrives separately from dataMsg because it can be slow.
type diskUsageMsg struct {
	usage docker.DiskUsage
	err   error
}

// errorMsg reports a failed action on the containers in ids (if any).
type errorMsg struct {
	err error
	ids []string
}

type fetchErrMsg struct{ err error }

type actionDoneMsg struct {
	status string
	ids    []string // containers the action was for
}

type historyMsg struct {
	id     string
	err    error
	layers []docker.Layer
}

type systemPruneDoneMsg struct {
	reclaimed uint64
	removed   int
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tick(), m.fetchData(nil), m.fetchDiskUsage())
}
