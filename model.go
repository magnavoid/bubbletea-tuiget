// tuiget — root Bubbletea model, focus state machine, and layout engine.
//
// Architecture overview:
//
//	┌──────────────────────────────────────────────────────────┐
//	│  Header (1 row): app title + version   user@remote-url  │
//	├──────────────────┬───────────────────────────────────────┤
//	│  Local Storage   │  Remote Browser                       │
//	│  (left panel)    │  (right panel, main workspace)        │
//	│  local.Panel     │  remote.Panel                         │
//	├──────────────────┴────────────────────────┬──────────────┤
//	│  Transfers                                │  Keys        │
//	│  transfers.Panel                          │  shortcuts   │
//	└───────────────────────────────────────────┴──────────────┘
//
// Focus state machine:
//
//	focusLocal ──Tab──► focusRemote ──Tab──► focusTransfers ──Tab──► focusLocal
//
// Key events hit the root Update first. Global keys (q, Tab, Shift+Tab) are
// consumed here; all other keys are forwarded by routeKey to whichever panel
// owns focus. Panels never see each other's key events.
//
// Progress messages (TickMsg, progress.FrameMsg) bypass the focus check and
// are always delivered to the transfers panel so animations continue in the
// background.
package main

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"runtime/debug"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tuiget/panels/local"
	"tuiget/panels/remote"
	"tuiget/panels/shortcuts"
	"tuiget/panels/transfers"
	"tuiget/styles"
	"tuiget/transfer"
)

// focusPanel is an enum identifying which panel currently owns keyboard input.
type focusPanel int

const (
	focusLocal     focusPanel = iota
	focusRemote               // default on startup — the main workspace
	focusTransfers            // the bottom queue panel
	focusCount                // sentinel used for modular Tab cycling
)

// Layout constants. transferH and shortcutsW are fixed; everything else is
// derived from the terminal dimensions on each WindowSizeMsg.
const (
	headerH    = 1  // the single top status bar row
	transferH  = 9  // outer height of the bottom row (transfers + shortcuts)
	shortcutsW = 24 // outer width of the shortcuts sidebar
)

// Model is the top-level Bubbletea model. It owns all panels and is
// responsible for routing messages, managing focus, and computing layout.
// Because Bubbletea passes the model by value on every Update, all panels
// must also be value-safe (no unexported pointer receivers that carry state).
type Model struct {
	local     local.Panel
	remote    remote.Panel
	transfers transfers.Panel
	shortcuts shortcuts.Panel
	provider  transfer.Provider
	focus     focusPanel
	termW     int
	termH     int
	nextID    int    // monotonically increasing transfer ID counter
	version   string // computed once at startup from build info
	userAtURL string // "username@provider.String()" shown in the header
}

// buildVersion reads the application version from Go's embedded build info.
// It prefers a proper module version tag, falls back to the short VCS commit
// hash (with "*" suffix when the working tree was dirty), and finally "dev"
// when no version information is available (e.g. plain `go run .`).
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev, modified string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			if len(s.Value) >= 7 {
				rev = s.Value[:7]
			}
		case "vcs.modified":
			if s.Value == "true" {
				modified = "*"
			}
		}
	}
	if rev != "" {
		return rev + modified
	}
	return "dev"
}

// shortcutsFor returns the context-sensitive shortcut list for the given panel.
// These are displayed in the shortcuts sidebar and update on every Tab press.
func shortcutsFor(f focusPanel) []shortcuts.Entry {
	base := []shortcuts.Entry{
		{Key: "tab", Desc: "next panel"},
		{Key: "q", Desc: "quit"},
	}
	switch f {
	case focusLocal:
		return append([]shortcuts.Entry{
			{Key: "↑↓", Desc: "navigate"},
			{Key: "enter", Desc: "open dir"},
			{Key: "→/l", Desc: "enter dir"},
			{Key: "←/h", Desc: "parent"},
		}, base...)
	case focusRemote:
		return append([]shortcuts.Entry{
			{Key: "↑↓", Desc: "navigate"},
			{Key: "enter", Desc: "download"},
			{Key: "→/l", Desc: "enter dir"},
			{Key: "←/h", Desc: "parent"},
		}, base...)
	case focusTransfers:
		return append([]shortcuts.Entry{
			{Key: "↑↓", Desc: "scroll"},
			{Key: "x", Desc: "cancel"},
		}, base...)
	}
	return base
}

// New initialises the root model with the given remote provider. The provider
// is the only external dependency; swap it out to connect to a real backend.
func New(prov transfer.Provider) Model {
	home, _ := os.UserHomeDir()
	ver := buildVersion()

	u, _ := user.Current()
	username := "user"
	if u != nil {
		username = u.Username
	}

	m := Model{
		provider:  prov,
		focus:     focusRemote,
		version:   ver,
		userAtURL: username + "@" + prov.String(),
	}
	m.local = local.New(home, 0, 0)
	m.remote = remote.New(prov, 0, 0)
	m.transfers = transfers.New(0, 0)
	m.shortcuts = shortcuts.New(0, 0)
	m.updateFocusState()
	return m
}

// Init returns the combined startup Cmds for all panels plus two demo
// transfers so the transfers panel shows live activity immediately.
func (m Model) Init() tea.Cmd {
	demoEntry := func(name, path string, size int64) tea.Cmd {
		return func() tea.Msg {
			return remote.EnqueueDownloadMsg{
				Entry: transfer.Entry{Name: name, Path: path, Size: size},
			}
		}
	}
	return tea.Batch(
		m.local.Init(),
		m.remote.Init(),
		m.transfers.Init(),
		demoEntry("archive.tar.gz", "/archive.tar.gz", 1_280_000_000),
		demoEntry("photo.jpg", "/media/photo.jpg", 3_145_728),
	)
}

// Update is the central message dispatcher. It handles global concerns (window
// resize, quit, focus cycling) and then routes panel-specific messages to the
// appropriate sub-model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.termW = msg.Width
		m.termH = msg.Height
		m.recalcLayout()
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "tab":
			m.focus = (m.focus + 1) % focusCount
			m.updateFocusState()
			return m, nil
		case "shift+tab":
			m.focus = (m.focus - 1 + focusCount) % focusCount
			m.updateFocusState()
			return m, nil
		default:
			cmds = append(cmds, m.routeKey(msg))
		}

	// Panel-internal messages are always routed to their originating panel,
	// regardless of which panel currently has focus.

	case local.DirLoadedMsg:
		var cmd tea.Cmd
		m.local, cmd = m.local.Update(msg)
		return m, cmd

	case remote.RemoteListedMsg:
		var cmd tea.Cmd
		m.remote, cmd = m.remote.Update(msg)
		return m, cmd

	// The remote panel emits EnqueueDownloadMsg when the user selects a file.
	// The root model is the right place to create a Transfer because it has
	// access to both the provider (for Download) and the local panel (for the
	// destination path).
	case remote.EnqueueDownloadMsg:
		m.nextID++
		id := fmt.Sprintf("dl-%d", m.nextID)
		ctx, cancel := context.WithCancel(context.Background())
		t := transfer.NewTransfer(id, msg.Entry.Path, m.local.SelectedPath(), msg.Entry.Size, false)
		t.Cancel = cancel
		_ = m.provider.Download(ctx, msg.Entry, m.local.SelectedPath(), t.SendCh())
		cmd := m.transfers.Enqueue(t)
		return m, cmd

	// Progress messages bypass focus and always go to the transfers panel.
	case transfers.TickMsg, progress.FrameMsg:
		var cmd tea.Cmd
		m.transfers, cmd = m.transfers.Update(msg)
		return m, cmd
	}

	return m, tea.Batch(cmds...)
}

// routeKey forwards a KeyMsg to whichever panel currently owns focus.
func (m *Model) routeKey(msg tea.KeyMsg) tea.Cmd {
	var cmd tea.Cmd
	switch m.focus {
	case focusLocal:
		m.local, cmd = m.local.Update(msg)
	case focusRemote:
		m.remote, cmd = m.remote.Update(msg)
	case focusTransfers:
		m.transfers, cmd = m.transfers.Update(msg)
	}
	return cmd
}

// updateFocusState propagates the current focus to all panels and refreshes
// the shortcuts sidebar. Called after every Tab / Shift+Tab.
func (m *Model) updateFocusState() {
	m.local.SetFocused(m.focus == focusLocal)
	m.remote.SetFocused(m.focus == focusRemote)
	m.transfers.SetFocused(m.focus == focusTransfers)
	m.shortcuts.SetEntries(shortcutsFor(m.focus))
}

// recalcLayout computes all panel dimensions from the current terminal size
// and calls SetSize on each panel. This is the only place where dimensions are
// calculated; panels never read terminal dimensions directly.
//
// Column allocation:
//
//	leftW  = termW / 3           (local browser)
//	rightW = termW - leftW       (remote browser; gets the remainder pixel)
//	transW = termW - shortcutsW  (transfers queue)
//
// Row allocation:
//
//	headerH   = 1                (top status bar)
//	midH      = termH - headerH - transferH
//	transferH = 9                (bottom row)
func (m *Model) recalcLayout() {
	leftW  := m.termW / 3
	rightW := m.termW - leftW
	midH   := m.termH - headerH - transferH
	transW := m.termW - shortcutsW

	m.local.SetSize(leftW, midH)
	m.remote.SetSize(rightW, midH)
	m.transfers.SetSize(transW, transferH)
	m.shortcuts.SetSize(shortcutsW, transferH)
}

// View assembles the full-screen layout from the three rendered sections.
// Returns "" until the first WindowSizeMsg so Bubbletea does not render a
// blank frame with incorrect dimensions.
func (m Model) View() string {
	if m.termW == 0 {
		return ""
	}
	header := m.renderHeader()
	mid    := lipgloss.JoinHorizontal(lipgloss.Top, m.local.View(), m.remote.View())
	bottom := lipgloss.JoinHorizontal(lipgloss.Top, m.transfers.View(), m.shortcuts.View())
	return lipgloss.JoinVertical(lipgloss.Left, header, mid, bottom)
}

// renderHeader produces the single top status bar:
//
//	tuiget - v1.2.3                         mike@sftp://server
func (m Model) renderHeader() string {
	title  := styles.Header.Render("tuiget - v" + m.version)
	remote := styles.HeaderHint.
		Width(m.termW - lipgloss.Width(title)).
		Align(lipgloss.Right).
		Render(m.userAtURL)
	return lipgloss.JoinHorizontal(lipgloss.Top, title, remote)
}
