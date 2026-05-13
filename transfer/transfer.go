// Package transfer defines the protocol-agnostic types used throughout tuiget.
//
// The central abstraction is the Provider interface, which decouples the TUI
// from any specific file-transfer protocol. Concrete implementations (SFTP,
// HTTP, FTP, …) only need to satisfy three methods; the rest of the application
// picks them up without modification.
//
// Progress is communicated through a buffered channel of ProgressUpdate values
// rather than via callbacks or polling, which keeps the backend goroutine and
// the Bubbletea event loop cleanly separated.
package transfer

import (
	"context"
	"fmt"
	"time"
)

// Entry describes a single item returned by a remote directory listing.
// Size is -1 for directories or whenever the remote cannot report a byte count.
type Entry struct {
	Name    string
	Path    string    // absolute remote path, e.g. "/docs/spec.pdf"
	Size    int64     // bytes; -1 means unknown
	IsDir   bool
	ModTime time.Time
}

// ProgressUpdate is a snapshot of transfer state pushed onto the progress
// channel by a backend goroutine. The channel is closed (and Done is true on
// the final message) when the transfer finishes or is cancelled.
type ProgressUpdate struct {
	BytesDone   int64
	BytesTotal  int64
	BytesPerSec float64
	Done        bool  // true on the last message; channel is closed immediately after
	Err         error // non-nil when the transfer failed or was cancelled
}

// Provider is the protocol-agnostic interface for remote filesystems.
//
// Implementations must be safe to call concurrently. Each Download/Upload call
// launches its own goroutine internally and reports progress on the supplied
// channel, which it closes when finished.
//
// To add a new protocol, implement this interface and pass the implementation
// to model.New — no other changes are required.
type Provider interface {
	// List returns the entries at remotePath. It is called inside a tea.Cmd
	// (already a goroutine) so it may block for I/O.
	List(ctx context.Context, remotePath string) ([]Entry, error)

	// Download fetches src and writes it to localDest, streaming ProgressUpdates
	// onto ch. It must close ch when done or on error.
	Download(ctx context.Context, src Entry, localDest string, ch chan<- ProgressUpdate) error

	// Upload sends localSrc to destDir on the remote, streaming ProgressUpdates
	// onto ch. It must close ch when done or on error.
	Upload(ctx context.Context, localSrc string, destDir Entry, ch chan<- ProgressUpdate) error

	// String returns a human-readable label shown in the header, e.g. "sftp://host/path".
	String() string
}

// Transfer is the live state for one in-flight or completed transfer.
// It is created by the root model when a download or upload is initiated and
// owned by the transfers panel for the lifetime of the session.
type Transfer struct {
	ID         string
	SrcPath    string
	DestPath   string
	TotalBytes int64
	DoneBytes  int64
	SpeedBPS   float64 // updated each tick from the most recent ProgressUpdate
	IsUpload   bool
	Done       bool
	Err        error
	StartedAt  time.Time

	// progressCh is buffered to 32 so the backend goroutine is never blocked
	// by a slow TUI tick cycle. The transfers panel drains it non-blockingly
	// every 100 ms.
	progressCh chan ProgressUpdate

	// Cancel stops the associated context, signalling the backend goroutine to
	// abort and send a final error ProgressUpdate before closing the channel.
	Cancel context.CancelFunc
}

// NewTransfer creates a Transfer with an initialised progress channel.
// The caller is responsible for calling Provider.Download / Provider.Upload
// and passing t.SendCh() as the destination channel.
func NewTransfer(id, src, dest string, totalBytes int64, isUpload bool) *Transfer {
	return &Transfer{
		ID:         id,
		SrcPath:    src,
		DestPath:   dest,
		TotalBytes: totalBytes,
		IsUpload:   isUpload,
		StartedAt:  time.Now(),
		progressCh: make(chan ProgressUpdate, 32),
	}
}

// ProgressCh returns the read-only end of the progress channel.
// Only the transfers panel should read from this.
func (t *Transfer) ProgressCh() <-chan ProgressUpdate { return t.progressCh }

// SendCh returns the write-only end of the progress channel.
// Pass this to Provider.Download or Provider.Upload.
func (t *Transfer) SendCh() chan<- ProgressUpdate { return t.progressCh }

// Percent returns the transfer completion as a 0.0–1.0 fraction.
func (t *Transfer) Percent() float64 {
	if t.TotalBytes == 0 {
		return 0
	}
	return float64(t.DoneBytes) / float64(t.TotalBytes)
}

// ETAString returns a human-readable time-remaining estimate like "1:23",
// or "—" when speed is unknown or the transfer is complete.
func (t *Transfer) ETAString() string {
	if t.SpeedBPS <= 0 || t.Done {
		return "—"
	}
	remaining := float64(t.TotalBytes-t.DoneBytes) / t.SpeedBPS
	d := time.Duration(remaining) * time.Second
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%d:%02d", m, s)
}

// SpeedString returns a human-readable transfer rate like "1.2 MB/s".
func (t *Transfer) SpeedString() string {
	bps := t.SpeedBPS
	switch {
	case bps >= 1_000_000:
		return fmt.Sprintf("%.1f MB/s", bps/1_000_000)
	case bps >= 1_000:
		return fmt.Sprintf("%.0f KB/s", bps/1_000)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}
