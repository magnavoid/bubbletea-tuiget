package remote

import (
	"fmt"

	"tuiget/styles"
	"tuiget/transfer"
)

// Item implements the bubbles list.Item and list.DefaultItem interfaces,
// wrapping a transfer.Entry so it can be displayed in the remote browser list.
type Item struct {
	Entry transfer.Entry
}

func (i Item) FilterValue() string { return i.Entry.Name }

func (i Item) Title() string {
	if i.Entry.IsDir {
		return styles.DirEntry.Render(i.Entry.Name + "/")
	}
	return styles.FileEntry.Render(i.Entry.Name)
}

func (i Item) Description() string {
	if i.Entry.IsDir {
		return styles.TransferMeta.Render("directory")
	}
	return styles.TransferMeta.Render(humanSize(i.Entry.Size))
}

// humanSize converts a byte count to a concise SI-prefixed string.
// Size -1 (unknown or directory) renders as an em dash.
func humanSize(b int64) string {
	switch {
	case b < 0:
		return "—"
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
