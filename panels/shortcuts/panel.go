// Package shortcuts implements the context-sensitive keyboard shortcut sidebar.
package shortcuts

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"tuiget/styles"
)

// Entry is a single key-description pair displayed in the sidebar.
type Entry struct {
	Key  string // the key or chord, e.g. "↑↓" or "enter"
	Desc string // what it does, e.g. "navigate"
}

// Panel is the read-only shortcuts sidebar. It is not part of the Tab focus
// cycle — it is a passive display updated by the root model via SetEntries
// whenever the focused panel changes.
//
// The panel supports scrolling for cases where the entry list exceeds the
// available height. ScrollUp / ScrollDown can be wired to global keybindings
// if desired; currently the entry sets are small enough that scrolling is
// rarely needed in practice.
type Panel struct {
	entries []Entry
	offset  int // index of the first visible entry
	width   int
	height  int
}

// New creates a Panel with the given initial dimensions.
func New(width, height int) Panel {
	return Panel{width: width, height: height}
}

// SetEntries replaces the displayed shortcuts and resets the scroll position.
// Called by the root model on every focus change.
func (p *Panel) SetEntries(entries []Entry) {
	p.entries = entries
	p.offset = 0
}

// SetSize is called by the root model on every WindowSizeMsg.
func (p *Panel) SetSize(w, h int) {
	p.width = w
	p.height = h
}

// ScrollUp moves the visible window one entry toward the top.
func (p *Panel) ScrollUp() {
	if p.offset > 0 {
		p.offset--
	}
}

// ScrollDown moves the visible window one entry toward the bottom.
func (p *Panel) ScrollDown() {
	if max := len(p.entries) - p.contentRows(); p.offset < max {
		p.offset++
	}
}

// contentRows returns the number of entry rows that fit inside the border.
func (p Panel) contentRows() int {
	h := p.height - 2 // top border row + bottom border row
	if h < 0 {
		return 0
	}
	return h
}

// View renders the sidebar. Scroll indicators (▲ / ▼) are inserted when the
// entry list is taller than the panel, consuming one row each so that content
// rows are never lost.
func (p Panel) View() string {
	ch := p.contentRows()

	canUp   := p.offset > 0
	canDown := p.offset+ch < len(p.entries)

	// Each scroll indicator consumes one visible row.
	available := ch
	if canUp {
		available--
	}
	if canDown {
		available--
	}
	end := p.offset + available
	if end > len(p.entries) {
		end = len(p.entries)
	}
	visible := p.entries[p.offset:end]

	const keyW = 7 // fixed column width for the key label
	var lines []string

	if canUp {
		lines = append(lines, styles.TransferMeta.PaddingLeft(1).Render("▲"))
	}
	for _, e := range visible {
		k := lipgloss.NewStyle().Foreground(styles.ColorTitle).Width(keyW).Render(e.Key)
		d := styles.TransferMeta.Render(e.Desc)
		lines = append(lines, " "+k+d)
	}
	if canDown {
		lines = append(lines, styles.TransferMeta.PaddingLeft(1).Render("▼"))
	}

	content := lipgloss.NewStyle().Width(p.width - 2).Height(p.height - 2).Render(strings.Join(lines, "\n"))
	return styles.TitledBox(content, "Keys", p.width, p.height, false)
}
