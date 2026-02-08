package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Entry represents a single M3U playlist entry
type Entry struct {
	Name      string
	URL       string
	Logo      string
	Group     string
	TvgID     string
	TvgName   string
	Duration  string
	RawExtInf string
}

// Group represents a collection of entries with the same group-title
type Group struct {
	Name    string
	Entries []Entry
}

// Parse M3U file and return entries grouped by group-title
func parseM3U(filename string) ([]Group, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	// Regex patterns for parsing EXTINF line
	tvgIDRegex := regexp.MustCompile(`tvg-id="([^"]*)"`)
	tvgNameRegex := regexp.MustCompile(`tvg-name="([^"]*)"`)
	tvgLogoRegex := regexp.MustCompile(`tvg-logo="([^"]*)"`)
	groupTitleRegex := regexp.MustCompile(`group-title="([^"]*)"`)
	durationRegex := regexp.MustCompile(`#EXTINF:(-?\d+)`)

	// Map to collect entries by group
	groupMap := make(map[string][]Entry)
	var currentEntry *Entry

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if strings.HasPrefix(line, "#EXTM3U") {
			continue
		}

		if strings.HasPrefix(line, "#EXTINF:") {
			currentEntry = &Entry{RawExtInf: line}

			if match := durationRegex.FindStringSubmatch(line); len(match) > 1 {
				currentEntry.Duration = match[1]
			}
			if match := tvgIDRegex.FindStringSubmatch(line); len(match) > 1 {
				currentEntry.TvgID = match[1]
			}
			if match := tvgNameRegex.FindStringSubmatch(line); len(match) > 1 {
				currentEntry.TvgName = match[1]
			}
			if match := tvgLogoRegex.FindStringSubmatch(line); len(match) > 1 {
				currentEntry.Logo = match[1]
			}
			if match := groupTitleRegex.FindStringSubmatch(line); len(match) > 1 {
				currentEntry.Group = match[1]
			}
			if idx := strings.LastIndex(line, ","); idx != -1 {
				currentEntry.Name = strings.TrimSpace(line[idx+1:])
			}
		} else if currentEntry != nil && line != "" && !strings.HasPrefix(line, "#") {
			currentEntry.URL = line
			groupName := currentEntry.Group
			if groupName == "" {
				groupName = "(No Group)"
			}
			groupMap[groupName] = append(groupMap[groupName], *currentEntry)
			currentEntry = nil
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// Convert map to sorted slice of groups
	var groups []Group
	for name, entries := range groupMap {
		groups = append(groups, Group{Name: name, Entries: entries})
	}
	sort.Slice(groups, func(i, j int) bool {
		return strings.ToLower(groups[i].Name) < strings.ToLower(groups[j].Name)
	})

	return groups, nil
}

// Save selected entries to a new M3U file
func savePlaylist(filename string, entries []Entry) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	writer.WriteString("#EXTM3U\n")

	for _, entry := range entries {
		writer.WriteString(entry.RawExtInf + "\n")
		writer.WriteString(entry.URL + "\n")
	}

	return writer.Flush()
}

// View level
type ViewLevel int

const (
	LevelGroups ViewLevel = iota
	LevelEntries
)

// Pane focus
type PaneFocus int

const (
	FocusLeft PaneFocus = iota
	FocusRight
)

// Model represents the application state
type model struct {
	groups          []Group
	filteredGroups  []Group
	currentGroup    *Group
	filteredEntries []Entry
	selectedEntries []Entry         // Ordered list of selected entries
	selectedSet     map[string]bool // Set for quick lookup by URL
	cursor          int
	rightCursor     int // Cursor for right pane
	rightViewport   int // Viewport for right pane
	searchInput     textinput.Model
	outputInput     textinput.Model
	mode            string // "browse", "search", "save"
	level           ViewLevel
	focus           PaneFocus
	viewport        int
	height          int
	width           int
	statusMessage   string
	totalEntries    int
}

// Styles
var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205"))

	paneTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("229")).
			Background(lipgloss.Color("63")).
			Padding(0, 1)

	paneTitleInactiveStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("252")).
				Background(lipgloss.Color("238")).
				Padding(0, 1)

	borderActiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("63"))

	borderInactiveStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("238"))

	cursorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212"))

	normalStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))

	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("243"))

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("86"))

	helpStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	checkStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("46"))

	breadcrumbStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("214")).
			Bold(true)

	selectedItemStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("252"))

	selectedItemActiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("212"))
)

func initialModel(groups []Group) model {
	ti := textinput.New()
	ti.Placeholder = "Type to search..."
	ti.CharLimit = 100
	ti.Width = 30

	oi := textinput.New()
	oi.Placeholder = "playlist.m3u"
	oi.CharLimit = 100
	oi.Width = 30

	totalEntries := 0
	for _, g := range groups {
		totalEntries += len(g.Entries)
	}

	return model{
		groups:          groups,
		filteredGroups:  groups,
		selectedEntries: []Entry{},
		selectedSet:     make(map[string]bool),
		cursor:          0,
		rightCursor:     0,
		rightViewport:   0,
		searchInput:     ti,
		outputInput:     oi,
		mode:            "browse",
		level:           LevelGroups,
		focus:           FocusLeft,
		viewport:        0,
		height:          24,
		width:           80,
		statusMessage:   "",
		totalEntries:    totalEntries,
	}
}

func (m model) Init() tea.Cmd {
	return textinput.Blink
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
		m.width = msg.Width

	case tea.KeyMsg:
		switch m.mode {
		case "browse":
			switch msg.String() {
			case "ctrl+c", "q":
				return m, tea.Quit

			case "tab":
				// Switch focus between panes
				if m.focus == FocusLeft {
					m.focus = FocusRight
				} else {
					m.focus = FocusLeft
				}

			case "up", "k":
				if m.focus == FocusLeft {
					if m.cursor > 0 {
						m.cursor--
						if m.cursor < m.viewport {
							m.viewport = m.cursor
						}
					}
				} else {
					if m.rightCursor > 0 {
						m.rightCursor--
						if m.rightCursor < m.rightViewport {
							m.rightViewport = m.rightCursor
						}
					}
				}

			case "down", "j":
				if m.focus == FocusLeft {
					maxIdx := m.getListLength() - 1
					if m.cursor < maxIdx {
						m.cursor++
						visibleHeight := m.getPaneHeight() - 4
						if m.cursor >= m.viewport+visibleHeight {
							m.viewport = m.cursor - visibleHeight + 1
						}
					}
				} else {
					maxIdx := len(m.selectedEntries) - 1
					if m.rightCursor < maxIdx {
						m.rightCursor++
						visibleHeight := m.getPaneHeight() - 4
						if m.rightCursor >= m.rightViewport+visibleHeight {
							m.rightViewport = m.rightCursor - visibleHeight + 1
						}
					}
				}

			case "pgup":
				if m.focus == FocusLeft {
					m.cursor -= 10
					if m.cursor < 0 {
						m.cursor = 0
					}
					m.viewport = m.cursor
				} else {
					m.rightCursor -= 10
					if m.rightCursor < 0 {
						m.rightCursor = 0
					}
					m.rightViewport = m.rightCursor
				}

			case "pgdown":
				if m.focus == FocusLeft {
					m.cursor += 10
					maxIdx := m.getListLength() - 1
					if m.cursor > maxIdx {
						m.cursor = maxIdx
					}
					visibleHeight := m.getPaneHeight() - 4
					if m.cursor >= m.viewport+visibleHeight {
						m.viewport = m.cursor - visibleHeight + 1
					}
				} else {
					m.rightCursor += 10
					maxIdx := len(m.selectedEntries) - 1
					if m.rightCursor > maxIdx {
						m.rightCursor = maxIdx
					}
					visibleHeight := m.getPaneHeight() - 4
					if m.rightCursor >= m.rightViewport+visibleHeight {
						m.rightViewport = m.rightCursor - visibleHeight + 1
					}
				}

			case "enter":
				if m.focus == FocusLeft {
					if m.level == LevelGroups && len(m.filteredGroups) > 0 {
						m.currentGroup = &m.filteredGroups[m.cursor]
						m.filteredEntries = m.currentGroup.Entries
						m.level = LevelEntries
						m.cursor = 0
						m.viewport = 0
						m.searchInput.SetValue("")
					}
				}

			case " ":
				if m.focus == FocusLeft {
					if m.level == LevelEntries && len(m.filteredEntries) > 0 {
						entry := m.filteredEntries[m.cursor]
						if m.selectedSet[entry.URL] {
							// Deselect
							m.selectedSet[entry.URL] = false
							newSelected := []Entry{}
							for _, e := range m.selectedEntries {
								if e.URL != entry.URL {
									newSelected = append(newSelected, e)
								}
							}
							m.selectedEntries = newSelected
						} else {
							// Select
							m.selectedSet[entry.URL] = true
							m.selectedEntries = append(m.selectedEntries, entry)
						}
					}
				}

			case "delete", "backspace":
				if m.focus == FocusRight && len(m.selectedEntries) > 0 {
					// Remove item from right pane
					if m.rightCursor >= 0 && m.rightCursor < len(m.selectedEntries) {
						entry := m.selectedEntries[m.rightCursor]
						m.selectedSet[entry.URL] = false
						m.selectedEntries = append(m.selectedEntries[:m.rightCursor], m.selectedEntries[m.rightCursor+1:]...)
						if m.rightCursor >= len(m.selectedEntries) && m.rightCursor > 0 {
							m.rightCursor--
						}
					}
				} else if m.focus == FocusLeft && m.level == LevelEntries {
					// Go back to groups
					m.level = LevelGroups
					m.currentGroup = nil
					m.filteredEntries = nil
					m.cursor = 0
					m.viewport = 0
					m.searchInput.SetValue("")
					m.filterGroups()
				}

			case "esc":
				if m.focus == FocusLeft {
					if m.level == LevelEntries {
						m.level = LevelGroups
						m.currentGroup = nil
						m.filteredEntries = nil
						m.cursor = 0
						m.viewport = 0
						m.searchInput.SetValue("")
						m.filterGroups()
					} else {
						m.searchInput.SetValue("")
						m.filterGroups()
					}
				}

			case "/":
				if m.focus == FocusLeft {
					m.mode = "search"
					m.searchInput.Focus()
					return m, textinput.Blink
				}

			case "s":
				m.mode = "save"
				m.outputInput.Focus()
				return m, textinput.Blink

			case "a":
				if m.focus == FocusLeft && m.level == LevelEntries {
					for _, entry := range m.filteredEntries {
						if !m.selectedSet[entry.URL] {
							m.selectedSet[entry.URL] = true
							m.selectedEntries = append(m.selectedEntries, entry)
						}
					}
				}

			case "n":
				m.selectedEntries = []Entry{}
				m.selectedSet = make(map[string]bool)
				m.rightCursor = 0
				m.rightViewport = 0
			}

		case "search":
			switch msg.String() {
			case "enter", "esc":
				m.mode = "browse"
				m.searchInput.Blur()
			case "ctrl+c":
				return m, tea.Quit
			default:
				m.searchInput, cmd = m.searchInput.Update(msg)
				if m.level == LevelGroups {
					m.filterGroups()
				} else {
					m.filterEntries()
				}
				return m, cmd
			}

		case "save":
			switch msg.String() {
			case "enter":
				filename := m.outputInput.Value()
				if filename == "" {
					filename = "playlist.m3u"
				}
				if len(m.selectedEntries) == 0 {
					m.statusMessage = "No entries selected!"
				} else {
					err := savePlaylist(filename, m.selectedEntries)
					if err != nil {
						m.statusMessage = fmt.Sprintf("Error: %v", err)
					} else {
						m.statusMessage = fmt.Sprintf("Saved %d entries to %s", len(m.selectedEntries), filename)
					}
				}
				m.mode = "browse"
				m.outputInput.Blur()
			case "esc":
				m.mode = "browse"
				m.outputInput.Blur()
			case "ctrl+c":
				return m, tea.Quit
			default:
				m.outputInput, cmd = m.outputInput.Update(msg)
				return m, cmd
			}
		}
	}

	return m, cmd
}

func (m *model) getListLength() int {
	if m.level == LevelGroups {
		return len(m.filteredGroups)
	}
	return len(m.filteredEntries)
}

func (m *model) getPaneHeight() int {
	return m.height - 6
}

func (m *model) filterGroups() {
	query := strings.ToLower(m.searchInput.Value())
	if query == "" {
		m.filteredGroups = m.groups
	} else {
		m.filteredGroups = nil
		for _, g := range m.groups {
			if strings.Contains(strings.ToLower(g.Name), query) {
				m.filteredGroups = append(m.filteredGroups, g)
			}
		}
	}
	m.cursor = 0
	m.viewport = 0
}

func (m *model) filterEntries() {
	if m.currentGroup == nil {
		return
	}
	query := strings.ToLower(m.searchInput.Value())
	if query == "" {
		m.filteredEntries = m.currentGroup.Entries
	} else {
		m.filteredEntries = nil
		for _, entry := range m.currentGroup.Entries {
			if strings.Contains(strings.ToLower(entry.Name), query) ||
				strings.Contains(strings.ToLower(entry.TvgName), query) {
				m.filteredEntries = append(m.filteredEntries, entry)
			}
		}
	}
	m.cursor = 0
	m.viewport = 0
}

func (m model) View() string {
	// Calculate pane widths
	leftWidth := m.width*2/3 - 2
	rightWidth := m.width/3 - 2
	paneHeight := m.getPaneHeight()

	if leftWidth < 20 {
		leftWidth = 20
	}
	if rightWidth < 15 {
		rightWidth = 15
	}

	// Build left pane content
	leftContent := m.buildLeftPane(leftWidth, paneHeight)

	// Build right pane content
	rightContent := m.buildRightPane(rightWidth, paneHeight)

	// Apply borders based on focus
	var leftPane, rightPane string
	if m.focus == FocusLeft {
		leftPane = borderActiveStyle.Width(leftWidth).Height(paneHeight).Render(leftContent)
		rightPane = borderInactiveStyle.Width(rightWidth).Height(paneHeight).Render(rightContent)
	} else {
		leftPane = borderInactiveStyle.Width(leftWidth).Height(paneHeight).Render(leftContent)
		rightPane = borderActiveStyle.Width(rightWidth).Height(paneHeight).Render(rightContent)
	}

	// Join panes horizontally
	panes := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)

	// Title
	title := titleStyle.Render("M3U Playlist Manager")

	// Status and help
	var status string
	if m.statusMessage != "" {
		status = statusStyle.Render(m.statusMessage)
	}

	help := helpStyle.Render("tab switch pane | / search | space select | del remove | a all | n none | s save | q quit")

	// Save dialog
	saveDialog := ""
	if m.mode == "save" {
		saveDialog = "\n" + titleStyle.Render("Save: ") + m.outputInput.View()
	}

	return title + "\n" + panes + "\n" + status + saveDialog + "\n" + help
}

func (m model) buildLeftPane(width, height int) string {
	var b strings.Builder

	// Title bar
	var titleBar string
	if m.level == LevelGroups {
		titleBar = "Groups"
	} else if m.currentGroup != nil {
		titleBar = m.currentGroup.Name
		if len(titleBar) > width-2 {
			titleBar = titleBar[:width-5] + "..."
		}
	}

	if m.focus == FocusLeft {
		b.WriteString(paneTitleStyle.Render(titleBar))
	} else {
		b.WriteString(paneTitleInactiveStyle.Render(titleBar))
	}
	b.WriteString("\n")

	// Search bar
	searchLabel := "/"
	if m.mode == "search" {
		searchLabel = ">"
	}
	searchLine := dimStyle.Render(searchLabel) + " " + m.searchInput.View()
	b.WriteString(searchLine + "\n")

	// Stats line
	var stats string
	if m.level == LevelGroups {
		stats = fmt.Sprintf("%d/%d groups", len(m.filteredGroups), len(m.groups))
	} else {
		stats = fmt.Sprintf("%d/%d entries", len(m.filteredEntries), len(m.currentGroup.Entries))
	}
	b.WriteString(dimStyle.Render(stats) + "\n")

	// List content
	listHeight := height - 5
	if listHeight < 1 {
		listHeight = 1
	}

	listLen := m.getListLength()
	endIdx := m.viewport + listHeight
	if endIdx > listLen {
		endIdx = listLen
	}

	for i := m.viewport; i < endIdx; i++ {
		var line string

		if m.level == LevelGroups {
			g := m.filteredGroups[i]
			name := g.Name
			countStr := fmt.Sprintf(" (%d)", len(g.Entries))
			maxNameLen := width - len(countStr) - 4
			if len(name) > maxNameLen {
				name = name[:maxNameLen-3] + "..."
			}
			line = name + dimStyle.Render(countStr)
		} else {
			entry := m.filteredEntries[i]
			checkbox := "[ ] "
			if m.selectedSet[entry.URL] {
				checkbox = checkStyle.Render("[x] ")
			}
			name := entry.Name
			maxNameLen := width - 7
			if len(name) > maxNameLen {
				name = name[:maxNameLen-3] + "..."
			}
			line = checkbox + name
		}

		if i == m.cursor && m.focus == FocusLeft {
			line = cursorStyle.Render("> " + line)
		} else {
			line = normalStyle.Render("  " + line)
		}

		b.WriteString(line + "\n")
	}

	// Padding
	for i := endIdx - m.viewport; i < listHeight; i++ {
		b.WriteString("\n")
	}

	return b.String()
}

func (m model) buildRightPane(width, height int) string {
	var b strings.Builder

	// Title bar
	titleBar := fmt.Sprintf("Selected (%d)", len(m.selectedEntries))
	if m.focus == FocusRight {
		b.WriteString(paneTitleStyle.Render(titleBar))
	} else {
		b.WriteString(paneTitleInactiveStyle.Render(titleBar))
	}
	b.WriteString("\n\n")

	// List content
	listHeight := height - 4
	if listHeight < 1 {
		listHeight = 1
	}

	if len(m.selectedEntries) == 0 {
		b.WriteString(dimStyle.Render("  No items selected\n"))
		for i := 1; i < listHeight; i++ {
			b.WriteString("\n")
		}
	} else {
		endIdx := m.rightViewport + listHeight
		if endIdx > len(m.selectedEntries) {
			endIdx = len(m.selectedEntries)
		}

		for i := m.rightViewport; i < endIdx; i++ {
			entry := m.selectedEntries[i]
			name := entry.Name
			maxNameLen := width - 4
			if len(name) > maxNameLen {
				name = name[:maxNameLen-3] + "..."
			}

			var line string
			if i == m.rightCursor && m.focus == FocusRight {
				line = selectedItemActiveStyle.Render("> " + name)
			} else {
				line = selectedItemStyle.Render("  " + name)
			}
			b.WriteString(line + "\n")
		}

		// Padding
		for i := endIdx - m.rightViewport; i < listHeight; i++ {
			b.WriteString("\n")
		}
	}

	return b.String()
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: m3u-tui <m3u-file>")
		fmt.Println("Example: m3u-tui playlist.m3u")
		os.Exit(1)
	}

	filename := os.Args[1]
	groups, err := parseM3U(filename)
	if err != nil {
		fmt.Printf("Error parsing M3U file: %v\n", err)
		os.Exit(1)
	}

	totalEntries := 0
	for _, g := range groups {
		totalEntries += len(g.Entries)
	}

	if totalEntries == 0 {
		fmt.Println("No entries found in the M3U file")
		os.Exit(1)
	}

	fmt.Printf("Loaded %d entries in %d groups from %s\n", totalEntries, len(groups), filename)

	p := tea.NewProgram(initialModel(groups), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running program: %v\n", err)
		os.Exit(1)
	}
}
