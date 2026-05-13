package transfer

import (
	"context"
	"math/rand"
	"time"
)

// MockProvider satisfies the Provider interface with a hard-coded in-memory
// directory tree and timer-driven progress simulation. It is the default
// backend used during development so the TUI can be exercised without a real
// remote server.
//
// To replace it with a real backend, implement Provider and pass the
// implementation to model.New in main.go.
type MockProvider struct {
	// tree maps absolute remote paths to their directory entries.
	tree map[string][]Entry
}

// NewMockProvider returns a MockProvider pre-populated with a two-level fake
// filesystem:
//
//	/
//	├── docs/
//	│   ├── spec.pdf
//	│   ├── notes.txt
//	│   └── api-reference.html
//	├── media/
//	│   ├── movie.mkv
//	│   ├── photo.jpg
//	│   └── audio.flac
//	├── archive.tar.gz
//	└── readme.md
func NewMockProvider() *MockProvider {
	now := time.Now()
	return &MockProvider{
		tree: map[string][]Entry{
			"/": {
				{Name: "docs", Path: "/docs", IsDir: true, Size: -1, ModTime: now},
				{Name: "media", Path: "/media", IsDir: true, Size: -1, ModTime: now},
				{Name: "archive.tar.gz", Path: "/archive.tar.gz", IsDir: false, Size: 1_280_000_000, ModTime: now},
				{Name: "readme.md", Path: "/readme.md", IsDir: false, Size: 4_096, ModTime: now},
			},
			"/docs": {
				{Name: "..", Path: "/", IsDir: true, Size: -1, ModTime: now},
				{Name: "spec.pdf", Path: "/docs/spec.pdf", IsDir: false, Size: 2_400_000, ModTime: now},
				{Name: "notes.txt", Path: "/docs/notes.txt", IsDir: false, Size: 8_192, ModTime: now},
				{Name: "api-reference.html", Path: "/docs/api-reference.html", IsDir: false, Size: 512_000, ModTime: now},
			},
			"/media": {
				{Name: "..", Path: "/", IsDir: true, Size: -1, ModTime: now},
				{Name: "movie.mkv", Path: "/media/movie.mkv", IsDir: false, Size: 4_700_000_000, ModTime: now},
				{Name: "photo.jpg", Path: "/media/photo.jpg", IsDir: false, Size: 3_145_728, ModTime: now},
				{Name: "audio.flac", Path: "/media/audio.flac", IsDir: false, Size: 89_400_000, ModTime: now},
			},
		},
	}
}

// List returns the directory entries at path after a simulated 50 ms network
// delay. Returns nil (not an error) for unknown paths.
func (m *MockProvider) List(ctx context.Context, path string) ([]Entry, error) {
	select {
	case <-time.After(50 * time.Millisecond):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return m.tree[path], nil
}

// Download simulates a file transfer at roughly 2–5 MB/s with per-tick jitter.
// It launches a goroutine that ticks every 100 ms, increments the byte counter
// by a random chunk, and pushes ProgressUpdates onto ch until the file is
// "complete" or the context is cancelled. The channel is always closed before
// the goroutine exits.
func (m *MockProvider) Download(ctx context.Context, src Entry, localDest string, ch chan<- ProgressUpdate) error {
	go func() {
		defer close(ch)
		total := src.Size
		if total <= 0 {
			total = 10_000_000
		}
		done := int64(0)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				ch <- ProgressUpdate{BytesDone: done, BytesTotal: total, Err: ctx.Err()}
				return
			case <-ticker.C:
				// 200–500 KB per 100 ms tick ≈ 2–5 MB/s
				chunk := int64(200_000 + rand.Intn(300_000))
				done += chunk
				if done >= total {
					done = total
					ch <- ProgressUpdate{
						BytesDone:   done,
						BytesTotal:  total,
						BytesPerSec: float64(chunk) * 10,
						Done:        true,
					}
					return
				}
				ch <- ProgressUpdate{
					BytesDone:   done,
					BytesTotal:  total,
					BytesPerSec: float64(chunk) * 10,
				}
			}
		}
	}()
	return nil
}

// Upload mirrors Download at a slightly slower simulated rate (1–2.5 MB/s).
// The total size is fixed at 50 MB because the local file is not actually read.
func (m *MockProvider) Upload(ctx context.Context, localSrc string, destDir Entry, ch chan<- ProgressUpdate) error {
	go func() {
		defer close(ch)
		total := int64(50_000_000)
		done := int64(0)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				ch <- ProgressUpdate{BytesDone: done, BytesTotal: total, Err: ctx.Err()}
				return
			case <-ticker.C:
				chunk := int64(100_000 + rand.Intn(150_000))
				done += chunk
				if done >= total {
					done = total
					ch <- ProgressUpdate{BytesDone: done, BytesTotal: total, BytesPerSec: float64(chunk) * 10, Done: true}
					return
				}
				ch <- ProgressUpdate{BytesDone: done, BytesTotal: total, BytesPerSec: float64(chunk) * 10}
			}
		}
	}()
	return nil
}

func (m *MockProvider) String() string { return "mock://localhost" }
