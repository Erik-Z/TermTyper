package cmd

import (
	"fmt"
	"strings"
	"time"

	"termtyper/database"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	leaderboardLimit   = 25
	leaderboardNameMax = 24
)

var (
	leaderboardModes      = []string{"timer", "words"}
	leaderboardModeLabels = []string{"Timer", "Words"}
	leaderboardWindows    = []string{"Today", "Last 7 days", "All time"}
)

// LeaderboardHandler shows the global ranking per mode and time window.
type LeaderboardHandler struct {
	*BaseStateHandler
	mode    int
	window  int
	entries []database.LeaderboardEntry
	rank    *database.RankedEntry
	loaded  bool
	err     error
}

func NewLeaderboardHandler() *LeaderboardHandler {
	return &LeaderboardHandler{BaseStateHandler: NewBaseStateHandler(StateLeaderboard)}
}

// leaderboardDataMsg carries the result of an asynchronous board load.
type leaderboardDataMsg struct {
	entries []database.LeaderboardEntry
	rank    *database.RankedEntry
	err     error
}

// OnEnter loads the board asynchronously; the data arrives as a message.
func (h *LeaderboardHandler) OnEnter(context *StateContext) tea.Cmd {
	h.loaded = false
	h.entries = nil
	h.rank = nil
	h.err = nil

	store := context.model.stores.Leaderboard
	if store == nil {
		h.loaded = true
		return nil
	}

	testType, since := leaderboardModes[h.mode], h.since()
	var userID int64
	if context.model.session != nil && context.model.session.User != nil {
		userID = context.model.session.User.Id
	}

	return func() tea.Msg {
		entries, err := store.Leaderboard(testType, since, leaderboardLimit)
		if err != nil {
			return leaderboardDataMsg{err: err}
		}
		var rank *database.RankedEntry
		if userID > 0 {
			rank, err = store.PlayerRank(testType, since, userID)
		}
		return leaderboardDataMsg{entries: entries, rank: rank, err: err}
	}
}

func (h *LeaderboardHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case leaderboardDataMsg:
		h.entries, h.rank, h.err = msg.entries, msg.rank, msg.err
		h.loaded = true
		return h, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "left", "h":
			h.mode = (h.mode - 1 + len(leaderboardModes)) % len(leaderboardModes)
			return h, h.OnEnter(context)
		case "right", "l":
			h.mode = (h.mode + 1) % len(leaderboardModes)
			return h, h.OnEnter(context)
		case "up", "k":
			h.window = (h.window - 1 + len(leaderboardWindows)) % len(leaderboardWindows)
			return h, h.OnEnter(context)
		case "down", "j":
			h.window = (h.window + 1) % len(leaderboardWindows)
			return h, h.OnEnter(context)
		}
	}
	return h, nil
}

// since is the lower bound of the selected window.
func (h *LeaderboardHandler) since() time.Time {
	now := time.Now().UTC()
	switch h.window {
	case 0:
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	case 1:
		return now.AddDate(0, 0, -7)
	default:
		return time.Time{}
	}
}

func (h *LeaderboardHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	termWidth, termHeight := screen.InnerWidth(), screen.InnerHeight()
	if termWidth < 1 || termHeight < 1 {
		return ""
	}

	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}

	styles := m.styles
	title := style("Leaderboard", styles.themeFunc)
	hint := style("← →: mode · ↑ ↓: window · esc: back", styles.toEnter)
	you := h.playerLine(user, h.rank, styles)

	selectors := []string{
		style(fmt.Sprintf("%-6s", "mode"), styles.toEnter) + " " + style("◂ "+leaderboardModeLabels[h.mode]+" ▸", styles.themeFunc),
		style(fmt.Sprintf("%-6s", "window"), styles.toEnter) + " " + style("◂ "+leaderboardWindows[h.window]+" ▸", styles.themeFunc),
	}

	var table []string
	switch {
	case !h.loaded:
		table = append(table, style("loading...", styles.toEnter))
	case h.err != nil:
		table = append(table, style(profileTruncate(h.err.Error(), termWidth), styles.mistake))
	case len(h.entries) == 0:
		table = append(table, style("No scores in this window yet.", styles.toEnter))
	default:
		nameWidth := min(leaderboardNameMax, max(termWidth-20, 6))
		table = append(table, style(fmt.Sprintf("  %2s  %-*s  %5s  %4s", "#", nameWidth, "player", "WPM", "ACC"), styles.toEnter))

		rows := max(termHeight-10, 1)
		for i, entry := range h.entries {
			if i >= rows {
				break
			}
			table = append(table, fmt.Sprintf("  %s  %s  %s  %s",
				style(fmt.Sprintf("%2d", i+1), styles.themeFunc),
				style(fmt.Sprintf("%-*s", nameWidth, profileTruncate(entry.Name, nameWidth)), styles.correct),
				style(fmt.Sprintf("%5.1f", entry.WPM), styles.correct),
				style(fmt.Sprintf("%3.0f%%", entry.Accuracy), styles.toEnter)))
		}
	}

	// Measure every group, then center the title, the selector pair and the
	// hint while keeping the table flush left.
	blockWidth := 0
	measure := func(s string) {
		if w := lipgloss.Width(s); w > blockWidth {
			blockWidth = w
		}
	}
	for _, s := range []string{title, hint, you} {
		measure(s)
	}
	for _, s := range selectors {
		measure(s)
	}
	for _, s := range table {
		measure(s)
	}

	selectorWidth := 0
	for _, s := range selectors {
		if w := lipgloss.Width(s); w > selectorWidth {
			selectorWidth = w
		}
	}
	selectorShift := max((blockWidth-selectorWidth)/2, 0)

	lines := []string{lipgloss.PlaceHorizontal(blockWidth, lipgloss.Center, title), ""}
	for _, s := range selectors {
		lines = append(lines, strings.Repeat(" ", selectorShift)+s)
	}
	lines = append(lines, "")
	lines = append(lines, table...)
	lines = append(lines, "", you, "", lipgloss.PlaceHorizontal(blockWidth, lipgloss.Center, hint))

	if len(lines) > termHeight {
		lines = lines[:termHeight]
	}

	return screen.Place(strings.Join(lines, "\n"))
}

// playerLine reports where the current user stands.
func (h *LeaderboardHandler) playerLine(user *database.ApplicationUser, rank *database.RankedEntry, styles Styles) string {
	if user == nil || user.Id <= 0 {
		return style("Sign in to appear on the leaderboard.", styles.toEnter)
	}
	if rank == nil {
		return style("You: no tests in this window.", styles.toEnter)
	}
	return style(fmt.Sprintf("You: #%d · %.1f WPM · %.0f%%", rank.Rank, rank.WPM, rank.Accuracy), styles.themeFunc)
}
