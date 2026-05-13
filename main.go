// tuiget is a terminal file transfer manager built with Bubbletea.
//
// It presents a three-panel layout: a local filesystem browser on the left,
// a remote file browser in the centre, and a live transfer queue at the bottom.
// The remote backend is protocol-agnostic — swap out transfer.MockProvider for
// a real SFTP, HTTP, or FTP implementation without touching the TUI code.
//
// Usage:
//
//	go run .
//
// Keybindings:
//
//	Tab / Shift+Tab   cycle panel focus
//	↑ ↓ / j k        navigate lists
//	Enter / → / l     open directory or queue download
//	← / h / Backspace parent directory
//	x                 cancel selected transfer (transfers panel)
//	q / Ctrl+C        quit
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"tuiget/transfer"
)

func main() {
	// Swap NewMockProvider() for a real implementation to connect to a live server.
	provider := transfer.NewMockProvider()
	m := New(provider)

	p := tea.NewProgram(
		m,
		tea.WithAltScreen(), // use the alternate screen buffer so the terminal is restored on exit
	)

	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
