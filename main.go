package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#7EE787")).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#30363D")).
			Padding(0, 2)
	subtitleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#8B949E"))
	promptStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#79C0FF")).Bold(true)
	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#0D1117")).
			Background(lipgloss.Color("#79C0FF")).
			Bold(true)
	headingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#D2A8FF")).Bold(true)
	sourceStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFA657"))
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#7EE787"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF7B72"))
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8B949E"))
	linkStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#56D4DD"))
)

type model struct {
	query        string
	lastQuery    string
	results      []TorrentSearchResult
	sourceErrors []string
	selected     int
	width        int
	height       int
	searching    bool
	showDetails  bool
}

type searchFinishedMsg struct {
	query   string
	outcome searchOutcome
}

func main() {
	program := tea.NewProgram(model{}, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "gotorr: %v\n", err)
		os.Exit(1)
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case searchFinishedMsg:
		m.searching = false
		m.lastQuery = msg.query
		m.results = msg.outcome.results
		m.sourceErrors = msg.outcome.errors
		m.selected = 0
		m.showDetails = false
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "ctrl+d":
			return m, tea.Quit
		case "enter":
			if m.searching {
				return m, nil
			}
			if strings.TrimSpace(m.query) == "" {
				return m, nil
			}
			if m.query == m.lastQuery && len(m.results) > 0 {
				m.showDetails = true
				return m, nil
			}
			m.searching = true
			m.sourceErrors = nil
			return m, runSearch(strings.TrimSpace(m.query))
		case "backspace", "ctrl+h":
			runes := []rune(m.query)
			if len(runes) > 0 {
				m.query = string(runes[:len(runes)-1])
			}
		case "up":
			if m.selected > 0 {
				m.selected--
			}
		case "down":
			if m.selected < len(m.results)-1 {
				m.selected++
			}
		case "esc":
			m.showDetails = false
		default:
			if !msg.Alt && len(msg.Runes) > 0 {
				m.query += string(msg.Runes)
				m.showDetails = false
			}
		}
	}
	return m, nil
}

func (m model) View() string {
	width := m.width
	if width < 64 {
		width = 80
	}
	height := m.height
	if height < 12 {
		height = 24
	}
	innerWidth := width - 6
	if innerWidth < 50 {
		innerWidth = 50
	}

	title := titleStyle.Width(innerWidth).Render("GOTORR  /  TORRENT SEARCH")
	intro := subtitleStyle.Render("Official project releases + open-license archive items  •  metadata search only")
	searchLine := lipgloss.JoinHorizontal(
		lipgloss.Left,
		promptStyle.Render("search › "),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#E6EDF3")).Render(m.query+"█"),
	)
	sources := mutedStyle.Render("Sources  ") +
		sourceStyle.Render("Debian") + mutedStyle.Render("  ·  ") +
		sourceStyle.Render("Ubuntu") + mutedStyle.Render("  ·  ") +
		sourceStyle.Render("Fedora") + mutedStyle.Render("  ·  ") +
		sourceStyle.Render("Internet Archive") + mutedStyle.Render(" (open-license metadata)")

	var status string
	switch {
	case m.searching:
		status = successStyle.Render("Searching all catalogs…")
	case m.lastQuery == "":
		status = mutedStyle.Render("Type a title or keyword, then press Enter.")
	case len(m.results) == 0:
		status = mutedStyle.Render(fmt.Sprintf("No matches for %q in the selected catalogs.", m.lastQuery))
	default:
		status = successStyle.Render(fmt.Sprintf("%d results for %q", len(m.results), m.lastQuery))
	}

	visibleRows := height - 15
	if visibleRows < 3 {
		visibleRows = 3
	}
	if visibleRows > 12 {
		visibleRows = 12
	}
	start := 0
	if m.selected >= visibleRows {
		start = m.selected - visibleRows + 1
	}
	end := start + visibleRows
	if end > len(m.results) {
		end = len(m.results)
	}

	rows := make([]string, 0, visibleRows)
	for index := start; index < end; index++ {
		result := m.results[index]
		labelWidth := innerWidth - 32
		if labelWidth < 12 {
			labelWidth = 12
		}
		name := truncateText(result.Name, labelWidth)
		row := fmt.Sprintf(" %-*s %-18s %8s", labelWidth, name, truncateText(result.Source, 18), formatBytes(result.PayloadSize))
		if index == m.selected {
			rows = append(rows, selectedStyle.Width(innerWidth-2).Render("›"+row))
		} else {
			rows = append(rows, lipgloss.NewStyle().Foreground(lipgloss.Color("#E6EDF3")).Render(" "+row))
		}
	}
	if len(rows) == 0 {
		rows = append(rows, mutedStyle.Render("  Search results will appear here."))
	}

	list := headingStyle.Render(fmt.Sprintf("RESULTS  %02d", len(m.results))) + "\n" + strings.Join(rows, "\n")
	var details string
	if m.showDetails && len(m.results) > 0 && m.selected < len(m.results) {
		result := m.results[m.selected]
		details = "\n" + headingStyle.Render("SELECTED TORRENT") + "\n" +
			sourceStyle.Render("Name     ") + result.Name + "\n" +
			sourceStyle.Render("Source   ") + result.Source + "\n" +
			sourceStyle.Render("Rights   ") + result.License + "\n" +
			sourceStyle.Render("Payload  ") + formatBytes(result.PayloadSize) + "\n" +
			sourceStyle.Render("Torrent  ") + linkStyle.Render(truncateText(result.TorrentURL, innerWidth-16)) + "\n" +
			mutedStyle.Render("This displays torrent metadata only; no payload is downloaded.")
	}

	var errorsView string
	if len(m.sourceErrors) > 0 {
		lines := make([]string, 0, len(m.sourceErrors)+1)
		lines = append(lines, errorStyle.Render("SOURCE WARNINGS"))
		for _, sourceErr := range m.sourceErrors {
			lines = append(lines, errorStyle.Render("• "+truncateText(sourceErr, innerWidth-3)))
		}
		errorsView = "\n" + strings.Join(lines, "\n")
	}

	footer := mutedStyle.Render("↑/↓ select  ·  Enter search/details  ·  Esc close details  ·  Ctrl+C quit")
	licenseNote := mutedStyle.Render("Up to 20 results per catalog. Internet Archive license labels come from item metadata and are not independently verified.")
	content := strings.Join([]string{
		title,
		intro,
		"",
		searchLine,
		sources,
		"",
		status,
		"",
		list,
		details,
		errorsView,
		"",
		licenseNote,
		footer,
	}, "\n")
	return lipgloss.NewStyle().Padding(1, 2).Width(width).Render(content)
}

func runSearch(query string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		return searchFinishedMsg{query: query, outcome: searchTorrentCatalogs(ctx, query)}
	}
}

func formatBytes(size int64) string {
	if size < 0 {
		return "unknown"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	value := float64(size)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d %s", size, units[unit])
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func truncateText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width < 2 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}
