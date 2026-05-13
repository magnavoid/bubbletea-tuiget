package local

import (
	"fmt"

	"tuiget/styles"
)

// Item implements the bubbles list.Item and list.DefaultItem interfaces for a
// single local filesystem entry. The bubbles list widget calls Title() and
// Description() to render each row; FilterValue() is used by the built-in
// fuzzy filter (disabled here, but required by the interface).
type Item struct {
	Name  string
	Path  string // absolute local path
	Size  int64  // bytes; 0 for directories (not stat'd)
	IsDir bool
}

func (i Item) FilterValue() string { return i.Name }

func (i Item) Title() string {
	if i.IsDir {
		return styles.DirEntry.Render(i.Name + "/")
	}
	return styles.FileEntry.Render(i.Name)
}

func (i Item) Description() string {
	if i.IsDir {
		return styles.TransferMeta.Render("directory")
	}
	return styles.TransferMeta.Render(humanSize(i.Size))
}

// humanSize converts a byte count to a concise SI-prefixed string.
func humanSize(b int64) string {
	switch {
	case b >= 1_000_000_000:
		return fmt.Sprintf("%.1f GB", float64(b)/1_000_000_000)
	case b >= 1_000_000:
		return fmt.Sprintf("%.1f MB", float64(b)/1_000_000)
	case b >= 1_000:
		return fmt.Sprintf("%.0f KB", float64(b)/1_000)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
