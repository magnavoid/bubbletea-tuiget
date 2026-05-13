# tuiget

A terminal file transfer manager built with [Bubbletea](https://github.com/charmbracelet/bubbletea). Browse a remote filesystem, queue downloads, and watch live progress bars — all without leaving the terminal.

```
tuiget - vdev                                          mike@mock://localhost
┌──[ Local Storage ]──────────────┐┌──[ Remote Browser ]─────────────────────┐
│ ../                             ││ /                                        │
│ .config/          directory     ││ docs/             directory              │
│ .local/           directory     ││ media/            directory              │
│ Downloads/        directory     ││ archive.tar.gz    1.3 GB                 │
│ Pictures/         directory     ││ > readme.md       4 KB                   │
│ readme.md         4 KB          ││                                          │
│                                 ││                                          │
└─────────────────────────────────┘└─────────────────────────────────────────┘
┌──[ Transfers ]─────────────────────── ↓ 3.2 MB/s ──┐┌──[ Keys ]───────────┐
│ archive.tar.gz    ████████░░░░░  52%  2.4 MB/s  0:03 ││ ↑↓     navigate    │
│ > photo.jpg       ████████████  100%  Done            ││ enter  download    │
│                                                        ││ →/l    enter dir   │
│                                                        ││ ←/h    parent      │
│                                                        ││ tab    next panel  │
│                                                        ││ q      quit        │
└────────────────────────────────────────────────────────┘└────────────────────┘
```

## Features

- **Three-panel layout** — local browser, remote browser, and live transfer queue
- **Protocol-agnostic backend** — implement one interface to add SFTP, HTTP, FTP, or any other protocol
- **Live progress bars** with speed, percentage, and ETA — spring-animated via [bubbles](https://github.com/charmbracelet/bubbles)
- **Aggregate speed display** in the transfers panel title bar
- **Context-sensitive shortcuts** sidebar that updates on focus change
- **Keyboard-first** navigation with vim bindings (`h`/`j`/`k`/`l`)
- **Version from git** — reads `vcs.revision` from Go build info automatically

## Keybindings

| Key | Action |
|-----|--------|
| `Tab` / `Shift+Tab` | Cycle panel focus |
| `↑` `↓` / `j` `k` | Navigate lists |
| `Enter` / `→` / `l` | Open directory / queue download |
| `←` / `h` / `Backspace` | Parent directory |
| `x` | Cancel selected transfer *(transfers panel)* |
| `q` / `Ctrl+C` | Quit |

## Getting Started

```bash
git clone <repo>
cd tuiget
go run .
```

Requires Go 1.22 or later.

## Project Structure

```
tuiget/
├── main.go                    # Entry point — wire provider, start program
├── model.go                   # Root Bubbletea model, focus FSM, layout engine
├── styles/
│   └── styles.go              # All lipgloss colours and the TitledBox helper
├── transfer/
│   ├── transfer.go            # Provider interface, Transfer struct, helpers
│   └── mock.go                # In-memory fake filesystem + simulated I/O
└── panels/
    ├── local/
    │   ├── item.go            # list.Item for local filesystem entries
    │   └── panel.go           # Local filesystem browser
    ├── remote/
    │   ├── item.go            # list.Item wrapping transfer.Entry
    │   └── panel.go           # Remote file browser with breadcrumb navigation
    ├── transfers/
    │   ├── panel.go           # Transfer queue, tick-poll loop, key handling
    │   └── row.go             # Per-transfer progress bar row renderer
    └── shortcuts/
        └── panel.go           # Context-sensitive keyboard shortcuts sidebar
```

## Adding a Real Backend

The entire TUI is decoupled from the transport layer through the `transfer.Provider` interface:

```go
type Provider interface {
    List(ctx context.Context, remotePath string) ([]Entry, error)
    Download(ctx context.Context, src Entry, localDest string, ch chan<- ProgressUpdate) error
    Upload(ctx context.Context, localSrc string, destDir Entry, ch chan<- ProgressUpdate) error
    String() string
}
```

To connect to a real server:

1. Create a new file (e.g. `transfer/sftp.go`) and implement `Provider`.
2. In `main.go`, replace `transfer.NewMockProvider()` with your implementation.
3. Nothing else changes.

`Download` and `Upload` each receive a `chan<- ProgressUpdate` that they must close when finished. Push `ProgressUpdate` values as bytes are transferred; the TUI drains the channel every 100 ms.

## Architecture Notes

**Progress is tick-polled, not goroutine-per-bar.** The transfers panel fires a `TickMsg` every 100 ms and non-blockingly drains each transfer's buffered progress channel. This keeps all state mutations on the single-threaded Bubbletea event loop and avoids goroutine proliferation.

**`progress.FrameMsg` is forwarded unconditionally.** The spring animation inside `bubbles/progress` emits frame messages independently of focus. The root model always delivers these to the transfers panel so bars animate smoothly in the background.

**`TitledBox` is the only border primitive.** All panels use `styles.TitledBox` instead of raw lipgloss borders. This ensures consistent `┌──[ Title ]──────┐` styling and supports an optional right-aligned label (used for aggregate speeds) without duplicating border-drawing logic.

**The `Provider.String()` return value** appears in the header as `user@<url>`. Make it a meaningful identifier, e.g. `"sftp://user@host/path"`.

## Dependencies

| Package | Purpose |
|---------|---------|
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | Elm-architecture TUI runtime |
| [charmbracelet/bubbles](https://github.com/charmbracelet/bubbles) | List and progress bar components |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | Terminal styling and layout |

## License

MIT — see [LICENSE](LICENSE).
