// Package styles centralises every lipgloss colour and style value used by the
// TUI panels. Keeping them here prevents the common mistake of recomputing
// lipgloss.NewStyle() calls inside View() on every render frame, and gives a
// single place to retheme the application.
package styles

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Terminal colour palette (256-colour indices unless noted).
var (
	ColorBorder      = lipgloss.Color("240") // unfocused panel border — mid-grey
	ColorBorderFocus = lipgloss.Color("33")  // focused panel border — bright blue
	ColorTitle       = lipgloss.Color("220") // section titles, filenames — amber
	ColorDim         = lipgloss.Color("244") // secondary text — light grey
	ColorMuted       = lipgloss.Color("238") // tertiary text — dark grey
	ColorDir         = lipgloss.Color("75")  // directory entries — sky blue
	ColorFile        = lipgloss.Color("252") // file entries — near-white
	ColorProgressFG  = "#3C8EFF"             // progress bar fill — accent blue (hex)
	ColorProgressBG  = "#1A1A2E"             // progress bar background (unused currently)
	ColorDone        = lipgloss.Color("76")  // completed transfer — green
	ColorError       = lipgloss.Color("196") // error state — red
)

// TitledBox renders a full bordered box whose top edge embeds a section title:
//
//	┌──[ Title ]─────────────────────────┐
//	│ content                            │
//	└────────────────────────────────────┘
//
// An optional rightLabel string is placed right-aligned in the top border,
// useful for live statistics like aggregate transfer speeds:
//
//	┌──[ Transfers ]──────── ↓ 2.4 MB/s ──┐
//
// content must already be rendered to exactly (width-2) × (height-2) by the
// caller (lipgloss.NewStyle().Width(w-2).Height(h-2).Render(…) works well).
// TitledBox then wraps it with the border, handling ANSI-aware padding for
// each interior line.
func TitledBox(content, title string, width, height int, focused bool, rightLabel ...string) string {
	bc := ColorBorder
	if focused {
		bc = ColorBorderFocus
	}
	lineStyle  := lipgloss.NewStyle().Foreground(bc)
	titleStyle := lipgloss.NewStyle().Foreground(ColorTitle).Bold(true)
	labelStyle := lipgloss.NewStyle().Foreground(ColorDim)

	inner  := width - 2  // usable columns between the two vertical border chars
	innerH := height - 2 // usable rows between top and bottom border lines

	// Build the top border line, optionally embedding a right-side label.
	titleStr := titleStyle.Render("[ " + title + " ]")
	titleW   := lipgloss.Width(titleStr)
	leftDash := 2 // dashes between ┌ and the opening [

	var top string
	if len(rightLabel) > 0 && rightLabel[0] != "" {
		labelStr := labelStyle.Render(rightLabel[0])
		labelW   := lipgloss.Width(labelStr)
		// Trailing section is " <label> ──┐" — 1 leading space + label + 3 chars (" ──┐").
		trailW  := 1 + labelW + 3
		midDash := inner - leftDash - titleW - trailW
		if midDash < 0 {
			midDash = 0
		}
		top = lineStyle.Render("┌"+strings.Repeat("─", leftDash)) +
			titleStr +
			lineStyle.Render(strings.Repeat("─", midDash)+" ") +
			labelStr +
			lineStyle.Render(" ──┐")
	} else {
		rightDash := inner - leftDash - titleW
		if rightDash < 0 {
			rightDash = 0
		}
		top = lineStyle.Render("┌"+strings.Repeat("─", leftDash)) +
			titleStr +
			lineStyle.Render(strings.Repeat("─", rightDash)+"┐")
	}

	// Split the pre-rendered content into lines and add side borders.
	// Content is already padded to innerH rows by the caller's Height() call,
	// but we guard against short content to avoid index panics.
	lines := strings.Split(content, "\n")
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	if len(lines) > innerH {
		lines = lines[:innerH]
	}

	rows := make([]string, 0, height)
	rows = append(rows, top)
	for _, line := range lines {
		// lipgloss.Width correctly measures visible width ignoring ANSI codes,
		// so padding here is safe even when line contains styled text.
		lw  := lipgloss.Width(line)
		pad := ""
		if lw < inner {
			pad = strings.Repeat(" ", inner-lw)
		}
		rows = append(rows, lineStyle.Render("│")+line+pad+lineStyle.Render("│"))
	}
	rows = append(rows, lineStyle.Render("└"+strings.Repeat("─", inner)+"┘"))

	return strings.Join(rows, "\n")
}

// Pre-allocated styles shared across all panels. These are package-level vars
// (not computed per-render) to avoid repeated allocation on every View() call.
var (
	// Header is used for the application title and panel section titles.
	Header = lipgloss.NewStyle().
		Bold(true).
		Foreground(ColorTitle).
		PaddingLeft(1)

	// HeaderHint renders the right-side text in the top status bar.
	HeaderHint = lipgloss.NewStyle().
			Foreground(ColorDim)

	// Breadcrumb renders the remote path navigation trail.
	Breadcrumb = lipgloss.NewStyle().
			Foreground(ColorDim).
			PaddingLeft(1)

	// BreadcrumbSep is the separator between path segments (" > ").
	BreadcrumbSep = lipgloss.NewStyle().
			Foreground(ColorMuted).
			SetString(" > ")

	// TransferFilename is the default (in-progress) filename colour in the transfers panel.
	TransferFilename = lipgloss.NewStyle().
				Foreground(ColorTitle)

	// TransferMeta is used for secondary transfer info: speed, ETA, size descriptions.
	TransferMeta = lipgloss.NewStyle().
			Foreground(ColorDim)

	// TransferDone colours completed transfer rows green.
	TransferDone = lipgloss.NewStyle().
			Foreground(ColorDone)

	// DirEntry colours directory names in file browsers.
	DirEntry = lipgloss.NewStyle().
			Foreground(ColorDir)

	// FileEntry colours regular file names in file browsers.
	FileEntry = lipgloss.NewStyle().
			Foreground(ColorFile)
)
