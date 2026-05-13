// Package local implements the left-hand local filesystem browser panel.
package local

import (
	"os"
	"path/filepath"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tuiget/styles"
)

// DirLoadedMsg is produced by the loadDir Cmd and routed back to this panel
// via the root model's Update switch. Using a message (rather than calling
// Update directly) keeps directory I/O off the Bubbletea event loop thread.
type DirLoadedMsg struct {
	Path    string
	Entries []Item
}

// Panel is the Bubbletea model for the local filesystem browser.
// All fields are value types so the panel is safe to copy when the root model
// is updated (Bubbletea's immutable-update pattern).
type Panel struct {
	list    list.Model
	cwd     string // currently displayed directory
	focused bool   // true when Tab focus is on this panel
	width   int    // outer width including border
	height  int    // outer height including border
}

// New creates a Panel rooted at startDir. Width and height are typically 0 at
// construction; recalcLayout calls SetSize before the first render.
func New(startDir string, width, height int) Panel {
	delegate := list.NewDefaultDelegate()
	// Match the focused-row highlight colour to the global focus accent.
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("33")).
		BorderForeground(lipgloss.Color("33"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("75")).
		BorderForeground(lipgloss.Color("33"))

	l := list.New(nil, delegate, width, height)
	l.SetShowTitle(false)      // title lives in TitledBox border
	l.SetShowHelp(false)       // help lives in the shortcuts sidebar
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false) // Tab is a global focus key; built-in filter would intercept it

	return Panel{list: l, cwd: startDir, width: width, height: height}
}

// Init returns a Cmd that asynchronously loads the starting directory.
func (p Panel) Init() tea.Cmd {
	return loadDir(p.cwd)
}

// loadDir returns a Cmd that reads the given directory on a background
// goroutine and delivers a DirLoadedMsg to the Bubbletea runtime.
func loadDir(path string) tea.Cmd {
	return func() tea.Msg {
		entries, _ := readDir(path) // errors silently produce an empty list
		return DirLoadedMsg{Path: path, Entries: entries}
	}
}

// readDir reads path and returns Item values suitable for the bubbles list.
// A ".." parent entry is prepended for any directory that is not the root,
// allowing keyboard-only upward navigation without a dedicated back key.
func readDir(path string) ([]Item, error) {
	des, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(des)+1)
	if path != "/" {
		items = append(items, Item{Name: "..", Path: filepath.Dir(path), IsDir: true})
	}
	for _, de := range des {
		fi, _ := de.Info()
		size := int64(0)
		if fi != nil && !de.IsDir() {
			size = fi.Size()
		}
		items = append(items, Item{
			Name:  de.Name(),
			Path:  filepath.Join(path, de.Name()),
			Size:  size,
			IsDir: de.IsDir(),
		})
	}
	return items, nil
}

// Update handles messages routed to this panel by the root model.
// Key events only arrive here when this panel has focus (the root model's
// routeKey handles dispatch). DirLoadedMsg is always routed here regardless
// of focus so that background directory loads complete correctly.
func (p Panel) Update(msg tea.Msg) (Panel, tea.Cmd) {
	switch msg := msg.(type) {
	case DirLoadedMsg:
		items := make([]list.Item, len(msg.Entries))
		for i, e := range msg.Entries {
			items[i] = e
		}
		cmd := p.list.SetItems(items)
		p.cwd = msg.Path
		return p, cmd

	case tea.KeyMsg:
		switch msg.String() {
		case "enter", "right", "l":
			if sel, ok := p.list.SelectedItem().(Item); ok && sel.IsDir {
				return p, loadDir(sel.Path)
			}
		case "backspace", "left", "h":
			if p.cwd != "/" {
				return p, loadDir(filepath.Dir(p.cwd))
			}
		default:
			// Delegate all other keys (↑ ↓ g G …) to the bubbles list.
			var cmd tea.Cmd
			p.list, cmd = p.list.Update(msg)
			return p, cmd
		}
	}
	return p, nil
}

// SetSize is called by the root model on every WindowSizeMsg.
// Width and height are the outer dimensions including the border.
func (p *Panel) SetSize(w, h int) {
	p.width = w
	p.height = h
	p.list.SetSize(w-2, h-2) // subtract 1 border char on each side
}

// SetFocused toggles the border highlight. The value is read only in View.
func (p *Panel) SetFocused(v bool) { p.focused = v }

// CWD returns the currently displayed directory path.
func (p Panel) CWD() string { return p.cwd }

// SelectedPath returns the directory that a downloaded file should land in.
// If the highlighted entry is a file, the file's parent directory is returned
// so the download destination stays meaningful regardless of cursor position.
func (p Panel) SelectedPath() string {
	if sel, ok := p.list.SelectedItem().(Item); ok {
		if sel.IsDir {
			return sel.Path
		}
		return filepath.Dir(sel.Path)
	}
	return p.cwd
}

// View renders the panel. It is called on every Bubbletea render cycle.
func (p Panel) View() string {
	content := lipgloss.NewStyle().Width(p.width - 2).Height(p.height - 2).Render(p.list.View())
	return styles.TitledBox(content, "Local Storage", p.width, p.height, p.focused)
}
