package game

import (
	"fmt"
	"strings"
	"time"

	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// historyViewportID names the test history list, for scrolling and its
// scrollbar.
const historyViewportID bloom.ID = "history"

type TestHistoryHandler struct {
	*BaseStateHandler
	buffer  *bloom.Buffer
	pos     bloom.ViewportPos
	records []ports.TestRecord
	loaded  bool
	err     error
}

func NewTestHistoryHandler() *TestHistoryHandler {
	return &TestHistoryHandler{
		BaseStateHandler: NewBaseStateHandler(StateTestHistory),
		buffer:           bloom.NewBuffer(""),
	}
}

func (h *TestHistoryHandler) OnEnter(context *StateContext) tea.Cmd {
	h.loaded = false
	h.err = nil
	h.records = nil
	h.pos = bloom.ViewportPos{}
	if h.buffer == nil {
		h.buffer = bloom.NewBuffer("")
	}
	h.buffer.SetContent("")

	m := context.model
	var user *ports.ApplicationUser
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
	if len(records) > 0 {
		rows := make([]string, len(records))
		for i, record := range records {
			rows[i] = historyRow(record)
		}
		h.buffer.SetContent(strings.Join(rows, "\n"))
	}
	h.loaded = true
	return nil
}

func (h *TestHistoryHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewProfileHandler(), nil
		case "up", "k", "down", "j", "pgup", "pgdown", "home", "end":
			h.scroll(context.model, msg.String())
		}
	}
	return h, nil
}

// scroll moves the viewport with the keys, using the rows of the last frame.
func (h *TestHistoryHandler) scroll(m *model, key string) {
	if m.ui == nil {
		return
	}
	frame := m.ui.Frame()
	if frame == nil {
		return
	}
	view, ok := frame.Viewport(historyViewportID)
	if !ok {
		return
	}
	switch key {
	case "up", "k":
		h.pos = view.Up(1)
	case "down", "j":
		h.pos = view.Down(1)
	case "pgup":
		h.pos = view.PageUp()
	case "pgdown":
		h.pos = view.PageDown()
	case "home":
		h.pos = view.Top()
	case "end":
		h.pos = view.Bottom()
	}
}

func (h *TestHistoryHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return ""
	}
	return bloom.Render(screen.InnerWidth(), screen.InnerHeight(), h.content(m))
}

func (h *TestHistoryHandler) RenderLayout(m *model) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return bloom.Text("")
	}
	return frameLayout(h.content(m), m.width, m.height, m.styles)
}

func (h *TestHistoryHandler) content(m *model) bloom.Child {
	styles := m.styles
	title := bloom.Text(style("Test History", styles.themeFunc))

	if !h.loaded {
		return historyMessage(title, style("loading...", styles.toEnter))
	}

	var user *ports.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}
	if user == nil || user.Id <= 0 {
		return historyMessage(title, style("Sign in to keep a test history.", styles.toEnter), style("esc: back", styles.toEnter))
	}
	if h.err != nil {
		return historyMessage(title, style(h.err.Error(), styles.mistake), style("esc: back", styles.toEnter))
	}

	rows := []bloom.Child{
		title,
		bloom.Fixed(1, nil),
		bloom.Text(style(fmt.Sprintf("%d tests", len(h.records)), styles.toEnter)),
		bloom.Fixed(1, nil),
	}
	if len(h.records) == 0 {
		rows = append(rows, bloom.Text(style("no tests yet", styles.toEnter)), bloom.Fill(nil))
	} else {
		buffer := h.buffer
		if buffer == nil {
			buffer = bloom.NewBuffer("")
		}
		viewport := bloom.Viewport(buffer).
			ID(historyViewportID).
			At(h.pos).
			OnScroll(func(pos bloom.ViewportPos) tea.Cmd {
				h.pos = pos
				return nil
			})
		rows = append(rows, bloom.Fill(bloom.Row(
			bloom.Fill(viewport),
			bloom.ScrollbarOf(historyViewportID).Style(bloom.ScrollbarStyle{
				ThumbStyle: lipgloss.NewStyle().Foreground(lipgloss.Color(styles.themeColor)),
			}),
		)))
	}
	rows = append(rows,
		bloom.Fixed(1, nil),
		bloom.Text(style("↑↓ scroll · esc: back", styles.toEnter)),
	)
	return bloom.Column(rows...)
}

// historyMessage centers a message block, for the states without a list.
func historyMessage(title bloom.Child, lines ...string) bloom.Child {
	children := []bloom.Child{title, bloom.Fixed(1, nil)}
	for i, line := range lines {
		if i > 0 {
			children = append(children, bloom.Fixed(1, nil))
		}
		children = append(children, bloom.Text(line))
	}
	return bloom.Centered(bloom.Column(children...))
}

func (h *TestHistoryHandler) load(m *model, user *ports.ApplicationUser) ([]ports.TestRecord, error) {
	if m.stores.History == nil {
		return nil, nil
	}
	return m.stores.History.TestHistory(user.Id, profileHistoryLimit)
}

func historyRow(r ports.TestRecord) string {
	duration := time.Duration(r.Duration * float64(time.Second))
	return fmt.Sprintf("%-11s  %-5s  %5.1fw  %4.0f%%  %5s",
		r.CreatedAt.Format("01-02 15:04"),
		profileModeName(r.TestType),
		r.WPM,
		r.Accuracy,
		profileDuration(duration))
}
