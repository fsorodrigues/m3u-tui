# m3u-tui

A terminal user interface (TUI) application for browsing, filtering, and managing M3U playlist files.

## Features

- Browse M3U playlists organized by group
- Search and filter groups and entries
- Select individual entries or entire groups
- Create custom playlists from selected entries
- Export selections to new M3U files
- Dual-pane interface with keyboard navigation

## Installation

### From Source

Requires Go 1.24 or later.

```bash
git clone https://github.com/fsorodrigues/m3u-tui.git
cd m3u-tui
go build -o m3u-tui
```

### Pre-built Binaries

Download the latest release from the [Releases](https://github.com/fsorodrigues/m3u-tui/releases) page.

## Usage

```bash
m3u-tui <m3u-file>
```

### Example

```bash
m3u-tui playlist.m3u
```

## Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `Tab` | Switch between left and right panes |
| `j` / `Down` | Move cursor down |
| `k` / `Up` | Move cursor up |
| `PgUp` / `PgDown` | Page up/down |
| `Enter` | Enter selected group |
| `Space` | Toggle selection of current entry |
| `a` | Select all entries in current group |
| `n` | Clear all selections |
| `Del` / `Backspace` | Remove selected item (right pane) / Go back (left pane) |
| `Esc` | Go back / Clear search |
| `/` | Start search |
| `s` | Save selected entries to file |
| `q` / `Ctrl+C` | Quit |

## Dependencies

- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [Bubbles](https://github.com/charmbracelet/bubbles) - TUI components
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) - Style definitions

## License

MIT License - see [LICENSE](LICENSE) for details.
