package cmd

import (
	"fmt"
	"strings"

	"termtyper/database"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// paletteAllowed reports where ';' opens the palette. Typing screens and
// text-entry forms keep the key for themselves.
func paletteAllowed(state StateType) bool {
	switch state {
	case StatePreAuth, StateMainMenu, StateProfile, StateTestHistory,
		StateLeaderboard, StateDaily, StateResults, StateReplay:
		return true
	}
	return false
}

// paletteRow is one selectable value of one setting.
type paletteRow struct {
	setting TestSetting
	value   string
	index   int
}

// PaletteHandler is the searchable settings overlay, opened with ';'.
type PaletteHandler struct {
	query    textinput.Model
	settings []TestSetting
	rows     []paletteRow
	filtered []paletteRow
	cursor   int
	message  string
}

func NewPaletteHandler(cfg *database.UserConfig) *PaletteHandler {
	query := textinput.New()
	query.Placeholder = "search settings"
	query.Prompt = "> "
	query.Focus()

	h := &PaletteHandler{
		query:    query,
		settings: newSettings(cfg),
	}
	for _, setting := range h.settings {
		for i, choice := range setting.Choices() {
			h.rows = append(h.rows, paletteRow{setting: setting, value: choice, index: i})
		}
	}
	h.filter()
	return h
}

// Init focuses the search field.
func (h *PaletteHandler) Init() tea.Cmd { return textinput.Blink }

// HandleInput processes one message. closed reports that the overlay should go.
func (h *PaletteHandler) HandleInput(msg tea.Msg, context *StateContext) (closed bool, cmd tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			return true, nil
		case "up":
			h.move(-1)
			return false, nil
		case "down":
			h.move(1)
			return false, nil
		case "enter":
			return h.apply(context)
		}
	}

	h.query, cmd = h.query.Update(msg)
	h.filter()
	return false, cmd
}

func (h *PaletteHandler) move(delta int) {
	if len(h.filtered) == 0 {
		return
	}
	h.cursor = (h.cursor + delta + len(h.filtered)) % len(h.filtered)
}

func (h *PaletteHandler) filter() {
	q := strings.ToLower(strings.TrimSpace(h.query.Value()))
	h.filtered = h.filtered[:0]
	for _, row := range h.rows {
		if q == "" || strings.Contains(strings.ToLower(row.setting.Label()+" "+row.value), q) {
			h.filtered = append(h.filtered, row)
		}
	}
	h.cursor = min(max(h.cursor, 0), max(len(h.filtered)-1, 0))
}

// apply commits the highlighted choice and closes the palette.
func (h *PaletteHandler) apply(context *StateContext) (bool, tea.Cmd) {
	if len(h.filtered) == 0 {
		return false, nil
	}

	row := h.filtered[h.cursor]
	row.setting.Select(row.index)
	if err := commitSettings(context, row.setting); err != nil {
		h.message = "Could not save: " + err.Error()
		return false, nil
	}
	return true, nil
}

// Overlay composites the palette over content, inside the app frame.
func (h *PaletteHandler) Overlay(content string, m *model) string {
	innerWidth, innerHeight := m.width-2, m.height-2
	if innerWidth < 1 || innerHeight < 1 {
		return content
	}

	base := lipgloss.Place(innerWidth, innerHeight, lipgloss.Left, lipgloss.Top, content)
	box := h.box(m, innerWidth, innerHeight)

	x := max((innerWidth-lipgloss.Width(box))/2, 0)
	y := max((innerHeight-lipgloss.Height(box))/2, 0)

	layers := []*lipgloss.Layer{
		lipgloss.NewLayer(base).ID("base"),
		lipgloss.NewLayer(box).ID("palette").X(x).Y(y).Z(1),
	}
	return lipgloss.NewCompositor(layers...).Render()
}

// box renders the palette panel.
func (h *PaletteHandler) box(m *model, innerWidth, innerHeight int) string {
	totalWidth := min(max(innerWidth*2/3, 44), max(innerWidth-4, 10))
	contentWidth := max(totalWidth-4, 6) // border and horizontal padding

	contentHeight := min(max(innerHeight-6, 4), 20)
	rowCount := max(contentHeight-3, 1) // search, blank and hint lines

	// Keep the cursor visible.
	start := 0
	if h.cursor >= rowCount {
		start = h.cursor - rowCount + 1
	}

	rows := make([]string, 0, rowCount)
	for i := start; i < len(h.filtered) && len(rows) < rowCount; i++ {
		row := h.filtered[i]
		marker := "  "
		if row.index == row.setting.Selected() {
			marker = "✓ "
		}
		line := profileTruncate(fmt.Sprintf("%s%-12s %s", marker, row.setting.Label(), row.value), contentWidth)
		if i == h.cursor {
			line = style(line, m.styles.themeFunc)
		} else {
			line = style(line, m.styles.correct)
		}
		rows = append(rows, line)
	}
	for len(rows) < rowCount {
		rows = append(rows, "")
	}

	h.query.SetWidth(max(contentWidth-3, 4))

	lines := []string{lipgloss.NewStyle().Width(contentWidth).Render(h.query.View()), ""}
	lines = append(lines, rows...)

	hint := "esc close · enter apply · ↑↓ move"
	if h.message != "" {
		hint = h.message
	}
	lines = append(lines, style(hint, m.styles.toEnter))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.styles.themeColor)).
		Padding(0, 1).
		Width(totalWidth).
		Render(strings.Join(lines, "\n"))
}
