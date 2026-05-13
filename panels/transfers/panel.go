// Package transfers implements the transfer queue panel at the bottom of the screen.
package transfers

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"tuiget/styles"
	"tuiget/transfer"
)

const tickInterval = 100 * time.Millisecond

// TickMsg is produced by the tick Cmd every 100 ms. The transfers panel uses
// it to drain progress channels and keep speeds and percentages current.
// It is also the heartbeat for the progress bar spring animation via the
// progress.FrameMsg messages that SetPercent emits.
type TickMsg struct{}

// Panel is the Bubbletea model for the transfer queue.
//
// Progress architecture (tick-poll pattern):
//
//  1. Init returns a tick() Cmd, scheduling the first TickMsg.
//  2. Each TickMsg triggers a non-blocking drain of every live transfer's
//     progress channel. This avoids one goroutine per bar and keeps all state
//     mutations on the single-threaded Bubbletea event loop.
//  3. SetPercent on the bubbles progress.Model returns a Cmd that drives the
//     spring animation; it emits progress.FrameMsg values that the root model
//     forwards to this panel unconditionally (regardless of which panel has
//     focus) so bars animate even in the background.
//  4. tick() reschedules itself at the end of each TickMsg handler.
type Panel struct {
	rows      []Row
	selected  int // index of the highlighted row (used when focused)
	scrollOff int // index of the first visible row
	focused   bool
	width     int
	height    int
}

// New creates an empty Panel.
func New(width, height int) Panel {
	return Panel{width: width, height: height}
}

// Init starts the 100 ms tick loop.
func (p Panel) Init() tea.Cmd {
	return tick()
}

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return TickMsg{} })
}

// Enqueue adds t to the queue, sizes its progress bar, and auto-selects the
// newest row so the user's eye is drawn to the most recently started transfer.
func (p *Panel) Enqueue(t *transfer.Transfer) tea.Cmd {
	row := newRow(t, p.barWidth())
	p.rows = append(p.rows, row)
	p.selected = len(p.rows) - 1
	return p.rows[len(p.rows)-1].Bar.SetPercent(0)
}

// SetFocused toggles the focused border and cursor rendering.
func (p *Panel) SetFocused(v bool) { p.focused = v }

// Update handles all messages relevant to this panel.
func (p Panel) Update(msg tea.Msg) (Panel, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Key events only arrive here when focusTransfers is active (root model routing).
		switch msg.String() {
		case "up", "k":
			if p.selected > 0 {
				p.selected--
				// Scroll up if the cursor moved above the visible window.
				if p.selected < p.scrollOff {
					p.scrollOff = p.selected
				}
			}
		case "down", "j":
			if p.selected < len(p.rows)-1 {
				p.selected++
				// Scroll down if the cursor moved below the visible window.
				if p.selected >= p.scrollOff+p.contentRows() {
					p.scrollOff = p.selected - p.contentRows() + 1
				}
			}
		case "x":
			// Cancel the selected transfer by triggering its context.
			if p.selected < len(p.rows) {
				r := &p.rows[p.selected]
				if !r.T.Done && r.T.Cancel != nil {
					r.T.Cancel()
				}
			}
		}
		return p, nil

	case TickMsg:
		// Drain each live transfer's progress channel non-blockingly.
		// Using `select { default: }` ensures we never block the event loop
		// even if a backend goroutine is temporarily idle.
		for i := range p.rows {
			r := &p.rows[i]
			if r.T.Done || r.T.Err != nil {
				continue
			}
			select {
			case upd, ok := <-r.T.ProgressCh():
				if !ok || upd.Done {
					r.T.Done = true
					r.T.DoneBytes = r.T.TotalBytes
					cmds = append(cmds, r.Bar.SetPercent(1.0))
				} else {
					if upd.Err != nil {
						r.T.Err = upd.Err
						continue
					}
					r.T.DoneBytes = upd.BytesDone
					r.T.SpeedBPS = upd.BytesPerSec
					cmds = append(cmds, r.Bar.SetPercent(r.T.Percent()))
				}
			default:
				// No update available this tick — that is normal.
			}
		}
		cmds = append(cmds, tick()) // reschedule
	}

	// Forward progress.FrameMsg to every bar so spring animations continue
	// smoothly regardless of which panel currently has keyboard focus.
	if _, isFrame := msg.(progress.FrameMsg); isFrame {
		for i := range p.rows {
			newBar, cmd := p.rows[i].Bar.Update(msg)
			p.rows[i].Bar = newBar.(progress.Model)
			cmds = append(cmds, cmd)
		}
	}

	return p, tea.Batch(cmds...)
}

// SetSize is called by the root model on every WindowSizeMsg.
// It also resizes the progress bar in every existing row.
func (p *Panel) SetSize(w, h int) {
	p.width = w
	p.height = h
	bw := p.barWidth()
	for i := range p.rows {
		p.rows[i].Bar.Width = bw
	}
}

// formatBPS converts a bytes-per-second value to a human-readable rate string.
func formatBPS(bps float64) string {
	switch {
	case bps >= 1_000_000:
		return fmt.Sprintf("%.1f MB/s", bps/1_000_000)
	case bps >= 1_000:
		return fmt.Sprintf("%.0f KB/s", bps/1_000)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

// aggregateLabel computes the total active download and upload speeds and
// returns a formatted string for the TitledBox right label, e.g. "↓ 3.2 MB/s".
// Returns "" when no transfers are currently active so the label disappears.
func (p Panel) aggregateLabel() string {
	var down, up float64
	for _, r := range p.rows {
		if r.T.Done || r.T.Err != nil {
			continue
		}
		if r.T.IsUpload {
			up += r.T.SpeedBPS
		} else {
			down += r.T.SpeedBPS
		}
	}
	if down == 0 && up == 0 {
		return ""
	}
	var parts []string
	if down > 0 {
		parts = append(parts, "↓ "+formatBPS(down))
	}
	if up > 0 {
		parts = append(parts, "↑ "+formatBPS(up))
	}
	return strings.Join(parts, "  ")
}

// barWidth computes the progress bar width that fits within the panel after
// reserving space for the name column, meta column, border, and spacing chars.
func (p Panel) barWidth() int {
	w := p.width - 2 - 22 - 28 - 8
	if w < 10 {
		return 10
	}
	return w
}

// contentRows returns the number of transfer rows that fit inside the border.
func (p Panel) contentRows() int {
	h := p.height - 2 // top border row + bottom border row
	if h < 1 {
		return 1
	}
	return h
}

// View renders the panel. The aggregate speed label is embedded in the top
// border via TitledBox's optional rightLabel parameter.
func (p Panel) View() string {
	var lines []string

	if len(p.rows) == 0 {
		lines = append(lines, styles.TransferMeta.PaddingLeft(1).Render(
			"No active transfers — press Enter on a remote file to download",
		))
	} else {
		maxRows := p.contentRows()
		start := p.scrollOff
		end := start + maxRows
		if end > len(p.rows) {
			end = len(p.rows)
		}
		for i, r := range p.rows[start:end] {
			sel := p.focused && (i+start) == p.selected
			lines = append(lines, r.render(p.width-2, sel))
		}
	}

	content := lipgloss.NewStyle().Width(p.width - 2).Height(p.height - 2).Render(strings.Join(lines, "\n"))
	return styles.TitledBox(content, "Transfers", p.width, p.height, p.focused, p.aggregateLabel())
}
