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
	page    int
	records []database.TestRecord
	loaded  bool
	err     error
}

func NewTestHistoryHandler() *TestHistoryHandler {
	return &TestHistoryHandler{BaseStateHandler: NewBaseStateHandler(StateTestHistory)}
}

// OnEnter loads the retained history once.
func (h *TestHistoryHandler) OnEnter(context *StateContext) tea.Cmd {
	h.loaded = false
	h.err = nil
	h.records = nil

	m := context.model
	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}
	if user == nil || user.Id <= 0 {
		h.loaded = true
		return nil
	}

	records, err := h.load(m, user)
	h.records = records
	h.err = err
	h.loaded = true
	h.clampPage(m)
	return nil
}

// pageRows is how many records one page shows at the current height.
func (h *TestHistoryHandler) pageRows(m *model) int {
	return max(m.height-2-3, 1) // header, hint and one row minimum
}

// clampPage keeps the page inside the list. It runs on input, never on render.
func (h *TestHistoryHandler) clampPage(m *model) {
	rows := h.pageRows(m)
	pageCount := (len(h.records) + rows - 1) / rows
	if pageCount < 1 {
		pageCount = 1
	}
	h.page = min(max(h.page, 0), pageCount-1)
}

func (h *TestHistoryHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewProfileHandler(), nil
		case "left", "h", "pgup":
			h.page--
			h.clampPage(context.model)
		case "right", "l", "pgdown":
			h.page++
			h.clampPage(context.model)
		}
	case tea.WindowSizeMsg:
		h.clampPage(context.model)
	}
	return h, nil
}

func (h *TestHistoryHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	if termWidth < 1 || termHeight < 1 {
		return ""
	}

	lines := []string{style("Test History", m.styles.themeFunc)}
	if !h.loaded {
		lines = append(lines, "", style("loading...", m.styles.toEnter))
		return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
	}

	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}
	if user == nil || user.Id <= 0 {
		lines = append(lines, "", style("Sign in to keep a test history.", m.styles.toEnter), "", style("esc: back", m.styles.toEnter))
		return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
	}

	if h.err != nil {
		lines = append(lines, "", style(h.err.Error(), m.styles.mistake), "", style("esc: back", m.styles.toEnter))
		return lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n"))
	}

	rows := h.pageRows(m)
	pageCount := (len(h.records) + rows - 1) / rows
	if pageCount < 1 {
		pageCount = 1
	}

	header := style(fmt.Sprintf("%d tests", len(h.records)), m.styles.toEnter) +
		style(fmt.Sprintf("   %d/%d   ← →", h.page+1, pageCount), m.styles.toEnter)
	lines = append(lines, header, "")

	if len(h.records) == 0 {
		lines = append(lines, style("no tests yet", m.styles.toEnter))
	}

	start := h.page * rows
	for i := start; i < len(h.records) && i < start+rows; i++ {
		lines = append(lines, style(profileTruncate(historyRow(h.records[i]), termWidth), m.styles.correct))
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
