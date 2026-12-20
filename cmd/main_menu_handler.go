package cmd

import (
	"fmt"
	"strings"
	"termtyper/database"
	"termtyper/stats"
	"termtyper/words"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// mainMenuColumns is the number of items shown per row in the main menu grid.
const mainMenuColumns = 2

type MainMenuHandler struct {
	*BaseStateHandler
	MainMenuSelection      []string
	cursor                 int
	level                  int
	timerTestWordGenerator words.WordGenerator
	wordTestWordGenerator  words.WordGenerator
	currentUser            *database.ApplicationUser
}

func NewMainMenuHandler(user *database.ApplicationUser, m *model) *MainMenuHandler {
	// Update model styles with user's theme preference
	themeName := user.Config.Theme
	if themeName == "" {
		themeName = "Magenta"
	}
	themeColor := GetThemeColor(themeName)
	m.styles = createStyles(m.termProfile, m.foregroundColor, themeColor)

	timerGen := words.NewGenerator()
	timerGen.Punctuation = user.Config.Punctuation

	wordGen := words.NewGenerator()
	wordGen.Punctuation = user.Config.Punctuation

	// Registered users get their level from their lifetime counters. Guests
	// and failed lookups simply leave the level out.
	level := 0
	if user.Id > 0 && m.stores.History != nil {
		if lifetime, err := m.stores.History.LifetimeStats(user.Id); err == nil && lifetime.Tests > 0 {
			level = stats.LevelForXP(lifetime.XP).Number
		}
	}

	return &MainMenuHandler{
		BaseStateHandler: NewBaseStateHandler(StateMainMenu),
		MainMenuSelection: []string{
			"Timer",
			"Word Count",
			"Zen",
			"Profile",
			"Config",
			"Leaderboard",
		},
		currentUser:            user,
		cursor:                 0,
		level:                  level,
		timerTestWordGenerator: timerGen,
		wordTestWordGenerator:  wordGen,
	}
}

// moveCursor walks the grid by whole rows and columns, wrapping at every edge.
func (h *MainMenuHandler) moveCursor(rowDelta, columnDelta int) {
	itemCount := len(h.MainMenuSelection)
	if itemCount == 0 {
		return
	}

	rows := (itemCount + mainMenuColumns - 1) / mainMenuColumns
	row := h.cursor / mainMenuColumns
	column := h.cursor % mainMenuColumns

	row = (row + rowDelta + rows) % rows
	column = (column + columnDelta + mainMenuColumns) % mainMenuColumns

	next := row*mainMenuColumns + column
	if next >= itemCount {
		// The last row can be short: fall back to its first item.
		next = row * mainMenuColumns
	}
	h.cursor = next
}

func (h *MainMenuHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "enter":
			if h.cursor < 0 || h.cursor >= len(h.MainMenuSelection) {
				return h, nil
			}
			switch h.MainMenuSelection[h.cursor] {
			case "Timer":
				return NewTimerTestHandler(*h), nil
			case "Word Count":
				return NewWordCountTestHandler(*h), nil
			case "Zen":
				return NewZenModeHandler(*h), nil
			case "Profile":
				return NewProfileHandler(), nil
			case "Config":
				return NewSettingsHandler(context.model.session.User), nil
			case "Leaderboard":
				return NewLeaderboardHandler(), nil
			}
		case "up", "k":
			h.moveCursor(-1, 0)

		case "down", "j":
			h.moveCursor(1, 0)

		case "left", "h":
			h.moveCursor(0, -1)

		case "right", "l":
			h.moveCursor(0, 1)

		case "esc":
			return NewPreAuthHandler(), nil
		}
	}
	return h, nil
}

func (h *MainMenuHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	displayName := m.session.User.Username
	if m.session.User.DisplayName != "" {
		displayName = m.session.User.DisplayName
	}

	title := "TermTyper - Welcome " + displayName
	if h.level > 0 {
		title += fmt.Sprintf(" (Level %d)", h.level)
	}
	termtyper := style(title, m.styles.themeFunc)
	termtyper = lipgloss.NewStyle().PaddingBottom(1).Render(termtyper)

	// Every cell is as wide as the widest item plus its cursor markers, so the
	// two columns line up whatever the selection is.
	cellWidth := 0
	for _, choice := range h.MainMenuSelection {
		if width := lipgloss.Width(choice) + 4; width > cellWidth { // 4 = "> " and " <"
			cellWidth = width
		}
	}
	const columnGap = 4

	var rows []string
	for start := 0; start < len(h.MainMenuSelection); start += mainMenuColumns {
		var cells []string
		for column := 0; column < mainMenuColumns && start+column < len(h.MainMenuSelection); column++ {
			index := start + column
			choice := h.MainMenuSelection[index]
			cell := wrapWithCursor(h.cursor == index, style(choice, m.styles.toEnter), m.styles.toEnter)
			cell += strings.Repeat(" ", cellWidth-lipgloss.Width(cell))
			cells = append(cells, cell)
		}
		line := strings.TrimRight(strings.Join(cells, strings.Repeat(" ", columnGap)), " ")
		rows = append(rows, lipgloss.NewStyle().PaddingTop(1).Render(line))
	}

	helpText := lipgloss.NewStyle().Faint(true).Render("\narrows or hjkl: move, enter: select, esc: logout")

	joined := lipgloss.JoinVertical(lipgloss.Left, append(append([]string{termtyper}, rows...), helpText)...)
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, s)

	return centeredText
}
