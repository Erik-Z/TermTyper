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

type LeaderboardHandler struct {
	*BaseStateHandler
	mode   int
	window int
}

func NewLeaderboardHandler() *LeaderboardHandler {
	return &LeaderboardHandler{BaseStateHandler: NewBaseStateHandler(StateLeaderboard)}
}

func (h *LeaderboardHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "left", "h":
			h.mode = (h.mode - 1 + len(leaderboardModes)) % len(leaderboardModes)
		case "right", "l":
			h.mode = (h.mode + 1) % len(leaderboardModes)
		case "up", "k":
			h.window = (h.window - 1 + len(leaderboardWindows)) % len(leaderboardWindows)
		case "down", "j":
			h.window = (h.window + 1) % len(leaderboardWindows)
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
	termWidth, termHeight := m.width-2, m.height-2
	if termWidth < 1 || termHeight < 1 {
		return ""
	}

	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}

	styles := m.styles
	testType := leaderboardModes[h.mode]
	since := h.since()

	var entries []database.LeaderboardEntry
	var rank *database.RankedEntry
	var err error
	if m.stores.Leaderboard != nil {
		entries, err = m.stores.Leaderboard.Leaderboard(testType, since, leaderboardLimit)
		if err == nil && user != nil && user.Id > 0 {
			rank, err = m.stores.Leaderboard.PlayerRank(testType, since, user.Id)
		}
	}

	lines := []string{
		style("Leaderboard", styles.themeFunc),
		"",
		"  " + style("mode", styles.toEnter) + "    " + style("◂ "+leaderboardModeLabels[h.mode]+" ▸", styles.themeFunc),
		"  " + style("window", styles.toEnter) + "  " + style("◂ "+leaderboardWindows[h.window]+" ▸", styles.themeFunc),
		"  " + style("← →: mode · ↑ ↓: window · esc: back", styles.toEnter),
		"",
	}

	switch {
	case err != nil:
		lines = append(lines, style(profileTruncate(err.Error(), termWidth), styles.mistake))
	case len(entries) == 0:
		lines = append(lines, style("No scores in this window yet.", styles.toEnter))
	default:
		nameWidth := min(leaderboardNameMax, max(termWidth-20, 6))
		lines = append(lines, "  "+style(fmt.Sprintf("%2s  %-*s  %5s  %4s", "#", nameWidth, "player", "WPM", "ACC"), styles.toEnter))

		rows := max(termHeight-len(lines)-3, 1) // leave room for the "you" line
		for i, entry := range entries {
			if i >= rows {
				break
			}
			lines = append(lines, fmt.Sprintf("  %s  %s  %s  %s",
				style(fmt.Sprintf("%2d", i+1), styles.themeFunc),
				style(fmt.Sprintf("%-*s", nameWidth, profileTruncate(entry.Name, nameWidth)), styles.correct),
				style(fmt.Sprintf("%5.1f", entry.WPM), styles.correct),
				style(fmt.Sprintf("%3.0f%%", entry.Accuracy), styles.toEnter)))
		}
	}

	lines = append(lines, "", h.playerLine(user, rank, styles))

	if len(lines) > termHeight {
		lines = lines[:termHeight]
	}

	return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}

func (h *LeaderboardHandler) playerLine(user *database.ApplicationUser, rank *database.RankedEntry, styles Styles) string {
	if user == nil || user.Id <= 0 {
		return style("Sign in to appear on the leaderboard.", styles.toEnter)
	}
	if rank == nil {
		return style("You: no tests in this window.", styles.toEnter)
	}
	return style(fmt.Sprintf("You: #%d · %.1f WPM · %.0f%%", rank.Rank, rank.WPM, rank.Accuracy), styles.themeFunc)
}
