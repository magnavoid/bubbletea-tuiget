// Package remote implements the main remote file browser panel.
package remote

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tuiget/styles"
	"tuiget/transfer"
)

// RemoteListedMsg is produced by listRemote and routed back to this panel by
// the root model after Provider.List completes on a background goroutine.
type RemoteListedMsg struct {
	Path    string
	Entries []transfer.Entry
	Err     error
}

// EnqueueDownloadMsg is sent upward to the root model when the user presses
// Enter on a remote file. The root model creates a Transfer and hands it to
// the transfers panel. This message travels up the component tree rather than
// being handled locally so the panel stays decoupled from transfer logic.
type EnqueueDownloadMsg struct {
	Entry transfer.Entry
}

// Panel is the Bubbletea model for the remote file browser.
type Panel struct {
	list     list.Model
	provider transfer.Provider
	stack    []string // navigation history; stack[len-1] is the current path
	focused  bool
	loading  bool // true while a Provider.List call is in flight
	width    int
	height   int
}

// New creates a Panel pointed at the root of the given provider.
func New(provider transfer.Provider, width, height int) Panel {
	delegate := list.NewDefaultDelegate()
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.
		Foreground(lipgloss.Color("33")).
		BorderForeground(lipgloss.Color("33"))
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.
		Foreground(lipgloss.Color("75")).
		BorderForeground(lipgloss.Color("33"))

	l := list.New(nil, delegate, width, height)
	l.SetShowTitle(false)
	l.SetShowHelp(false)
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)

	return Panel{
		list:     l,
		provider: provider,
		stack:    []string{"/"}, // always start at root
		width:    width,
		height:   height,
	}
}

// Init issues an async listing of the root directory.
func (p Panel) Init() tea.Cmd {
	return listRemote(p.provider, "/")
}

// listRemote returns a Cmd that calls Provider.List on a background goroutine
// and wraps the result in a RemoteListedMsg for the Bubbletea runtime.
func listRemote(prov transfer.Provider, path string) tea.Cmd {
	return func() tea.Msg {
		entries, err := prov.List(context.Background(), path)
		return RemoteListedMsg{Path: path, Entries: entries, Err: err}
	}
}

// Update handles messages routed to this panel by the root model.
func (p Panel) Update(msg tea.Msg) (Panel, tea.Cmd) {
	switch msg := msg.(type) {
	case RemoteListedMsg:
		if msg.Err != nil {
			p.loading = false
			return p, nil // TODO: surface error state in View
		}
		p.loading = false
		items := make([]list.Item, len(msg.Entries))
		for i, e := range msg.Entries {
			items[i] = Item{Entry: e}
		}
		cmd := p.list.SetItems(items)
		return p, cmd

	case tea.KeyMsg:
		switch msg.String() {
		case "enter", "right", "l":
			sel, ok := p.list.SelectedItem().(Item)
			if !ok {
				return p, nil
			}
			if sel.Entry.IsDir {
				// ".." is a synthetic entry; pop the stack instead of pushing.
				if sel.Entry.Name == ".." && len(p.stack) > 1 {
					p.stack = p.stack[:len(p.stack)-1]
				} else if sel.Entry.Name != ".." {
					p.stack = append(p.stack, sel.Entry.Path)
				}
				p.loading = true
				return p, listRemote(p.provider, p.stack[len(p.stack)-1])
			}
			// File selected — ask the root model to start a download.
			entry := sel.Entry
			return p, func() tea.Msg { return EnqueueDownloadMsg{Entry: entry} }

		case "backspace", "left", "h":
			if len(p.stack) > 1 {
				p.stack = p.stack[:len(p.stack)-1]
				p.loading = true
				return p, listRemote(p.provider, p.stack[len(p.stack)-1])
			}

		default:
			var cmd tea.Cmd
			p.list, cmd = p.list.Update(msg)
			return p, cmd
		}
	}
	return p, nil
}

// SetSize is called by the root model on every WindowSizeMsg.
func (p *Panel) SetSize(w, h int) {
	p.width = w
	p.height = h
	p.list.SetSize(w-2, h-3) // subtract 1 border char each side + 1 breadcrumb row
}

// SetFocused toggles the border highlight.
func (p *Panel) SetFocused(v bool) { p.focused = v }

// breadcrumb builds the " / docs / media " path string from the navigation stack.
func (p Panel) breadcrumb() string {
	if len(p.stack) == 0 {
		return "/"
	}
	sep := styles.BreadcrumbSep.String()
	parts := make([]string, len(p.stack))
	for i, s := range p.stack {
		if s == "/" {
			parts[i] = "/"
		} else {
			// Extract the last path segment for a compact display.
			segs := strings.Split(strings.Trim(s, "/"), "/")
			parts[i] = segs[len(segs)-1]
		}
	}
	return strings.Join(parts, sep)
}

// View renders the panel with a breadcrumb row above the file list.
func (p Panel) View() string {
	crumb := styles.Breadcrumb.Render(p.breadcrumb())
	body := p.list.View()
	if p.loading {
		body = styles.TransferMeta.Render("  Loading...")
	}
	inner := lipgloss.JoinVertical(lipgloss.Left, crumb, body)
	content := lipgloss.NewStyle().Width(p.width - 2).Height(p.height - 2).Render(inner)
	return styles.TitledBox(content, "Remote Browser", p.width, p.height, p.focused)
}
