package cmd

import (
	"reflect"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type PreAuthHandler struct {
	*BaseStateHandler
	authMenu []State
	cursor   int
}

func (h *PreAuthHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	newCursor := h.cursor
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			if _, ok := h.authMenu[newCursor].(GuestLogin); ok {
				guestUser := newGuestUser()
				context.model.session.User = guestUser
				return NewMainMenuHandler(guestUser, context.model), nil
			}
			switch h.authMenu[newCursor].(type) {
			case Login:
				return NewLoginHandler(""), nil
			case Register:
				return NewRegisterHandler("", "", "", "", ""), nil
			}
		case "up", "k":
			if h.cursor == 0 {
				newCursor = len(h.authMenu) - 1
			} else {
				newCursor--
			}
		case "down", "j":
			if h.cursor == len(h.authMenu)-1 {
				newCursor = 0
			} else {
				newCursor++
			}
		}
	}
	h.cursor = newCursor
	return h, nil
}

func (h *PreAuthHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	termtyper := style("TermTyper", m.styles.themeFunc)
	termtyper = lipgloss.NewStyle().PaddingBottom(1).Render(termtyper)

	var authMenu []string
	menuItemsStyle := lipgloss.NewStyle().PaddingTop(1)

	for i, choice := range h.authMenu {
		choiceShow := style(reflect.TypeOf(choice).Name(), m.styles.toEnter)

		choiceShow = wrapWithCursor(h.cursor == i, choiceShow, m.styles.toEnter)
		choiceShow = menuItemsStyle.Render(choiceShow)
		authMenu = append(authMenu, choiceShow)
	}

	joined := lipgloss.JoinVertical(lipgloss.Left, append([]string{termtyper}, authMenu...)...)
	joined = lipgloss.JoinVertical(lipgloss.Left, joined,
		lipgloss.NewStyle().PaddingTop(1).Render(style("↑↓/jk: move · enter: select", m.styles.toEnter)))
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, s)

	return centeredText
}

func NewPreAuthHandler() *PreAuthHandler {
	return &PreAuthHandler{
		BaseStateHandler: NewBaseStateHandler(StatePreAuth),
		authMenu: []State{
			Register{},
			Login{},
			GuestLogin{},
		},
		cursor: 0,
	}
}
