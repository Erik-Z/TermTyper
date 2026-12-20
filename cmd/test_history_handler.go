package cmd

import (
	"fmt"
	"strings"
	"time"

	"termtyper/database"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type TestHistoryHandler struct {
	*BaseStateHandler
	page int
}

func NewTestHistoryHandler() *TestHistoryHandler {
	return &TestHistoryHandler{BaseStateHandler: NewBaseStateHandler(StateTestHistory)}
}

func (h *TestHistoryHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewProfileHandler(), nil
		case "left", "h", "pgup":
			h.page--
		case "right", "l", "pgdown":
			h.page++
		}
	}
	return h, nil
}

func (h *TestHistoryHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	if termWidth < 1 || termHeight < 1 {
		return ""
	}

	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}

	lines := []string{style("Test History", m.styles.themeFunc)}
	if user == nil || user.Id <= 0 {
		lines = append(lines,
			"",
			style("Sign in to keep a test history.", m.styles.toEnter),
			"",
			style("esc: back", m.styles.toEnter),
		)
		return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
	}

	records, err := h.load(m, user)
	if err != nil {
		lines = append(lines, "", style(err.Error(), m.styles.mistake), "", style("esc: back", m.styles.toEnter))
		return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
	}

	rows := max(termHeight-3, 1) // header, hint and one row minimum
	pageCount := (len(records) + rows - 1) / rows
	if pageCount < 1 {
		pageCount = 1
	}
	h.page = min(max(h.page, 0), pageCount-1)

	header := style(fmt.Sprintf("%d tests", len(records)), m.styles.toEnter) +
		style(fmt.Sprintf("   %d/%d   ← →", h.page+1, pageCount), m.styles.toEnter)
	lines = append(lines, header, "")

	if len(records) == 0 {
		lines = append(lines, style("no tests yet", m.styles.toEnter))
	}

	start := h.page * rows
	for i := start; i < len(records) && i < start+rows; i++ {
		lines = append(lines, style(profileTruncate(historyRow(records[i]), termWidth), m.styles.correct))
	}

	lines = append(lines, "", style("esc: back", m.styles.toEnter))

	return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
}

func (h *TestHistoryHandler) load(m *model, user *database.ApplicationUser) ([]database.TestRecord, error) {
	if m.stores.History == nil {
		return nil, nil
	}
	return m.stores.History.TestHistory(user.Id, profileHistoryLimit)
}

func historyRow(r database.TestRecord) string {
	duration := time.Duration(r.Duration * float64(time.Second))
	return fmt.Sprintf("%-11s  %-5s  %5.1fw  %4.0f%%  %5s",
		r.CreatedAt.Format("01-02 15:04"),
		profileModeName(r.TestType),
		r.WPM,
		r.Accuracy,
		profileDuration(duration))
}
