package transfers

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/lipgloss"

	"tuiget/styles"
	"tuiget/transfer"
)

// Row pairs a live Transfer record with its bubbles progress bar widget.
// The Bar is updated via SetPercent each tick; the spring animation is driven
// by progress.FrameMsg messages forwarded unconditionally by the root model.
type Row struct {
	T   *transfer.Transfer
	Bar progress.Model
}

// newRow creates a Row with a freshly initialised progress bar sized to barWidth.
func newRow(t *transfer.Transfer, barWidth int) Row {
	bar := progress.New(
		progress.WithSolidFill(styles.ColorProgressFG),
		progress.WithWidth(barWidth),
		progress.WithoutPercentage(), // percentage is rendered in the meta column
	)
	return Row{T: t, Bar: bar}
}

// render produces a single fixed-layout line for one transfer:
//
//	filename.ext       ████████░░░░  52%  1.2 MB/s  ETA: 0:03
//
// The layout is divided into three columns:
//   - Name  (nameWidth chars, left-aligned, truncated with "…" if needed)
//   - Bar   (variable width filling the remaining space)
//   - Meta  (metaWidth chars: percentage, speed, ETA or status)
//
// selected renders the name in cyan+bold with a "> " cursor prefix, used when
// the transfers panel has keyboard focus and this row is highlighted.
func (r Row) render(totalWidth int, selected bool) string {
	const nameWidth = 22
	const metaWidth = 28 // wide enough for "100%  1.2 MB/s  ETA: 0:00"

	barWidth := totalWidth - nameWidth - metaWidth - 6 // 6 = spacing chars
	if barWidth < 10 {
		barWidth = 10
	}
	r.Bar.Width = barWidth

	// Extract just the filename from the full source path.
	name := r.T.SrcPath
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		name = name[idx+1:]
	}
	if len(name) > nameWidth-1 {
		name = name[:nameWidth-4] + "..."
	}

	var nameStr string
	switch {
	case selected:
		nameStr = lipgloss.NewStyle().
			Foreground(lipgloss.Color("51")). // cyan accent for selected row
			Bold(true).
			Width(nameWidth).
			Render("> " + name)
	case r.T.Done:
		nameStr = styles.TransferDone.Width(nameWidth).Render(name)
	default:
		nameStr = styles.TransferFilename.Width(nameWidth).Render(name)
	}

	barStr := r.Bar.ViewAs(r.T.Percent())
	pct := fmt.Sprintf("%3.0f%%", r.T.Percent()*100)

	var meta string
	switch {
	case r.T.Done:
		meta = styles.TransferDone.Render("Done")
	case r.T.Err != nil:
		meta = styles.TransferMeta.Foreground(lipgloss.Color("196")).Render("Error")
	default:
		meta = styles.TransferMeta.Render(
			fmt.Sprintf("%s  %s  ETA: %s", pct, r.T.SpeedString(), r.T.ETAString()),
		)
	}

	return lipgloss.JoinHorizontal(lipgloss.Center, nameStr, " ", barStr, " ", meta)
}
