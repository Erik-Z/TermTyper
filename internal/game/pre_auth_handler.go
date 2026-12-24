package game

import (
	"reflect"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fig"
	"bloomfx.dev/bloom/fig/fonts"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// preAuthClickMsg selects a clicked auth menu item.
type preAuthClickMsg struct{ index int }

type PreAuthHandler struct {
	*BaseStateHandler
	authMenu []State
	cursor   int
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

func (h *PreAuthHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case preAuthClickMsg:
		h.cursor = msg.index
		return h, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter":
			if _, ok := h.authMenu[h.cursor].(GuestLogin); ok {
				guestUser := NewGuestUser()
				context.model.session.User = guestUser
				return NewMainMenuHandler(guestUser, context.model), nil
			}
			switch h.authMenu[h.cursor].(type) {
			case Login:
				return NewLoginHandler(""), nil
			case Register:
				return NewRegisterHandler("", "", "", "", ""), nil
			}
		case "up", "k":
			if h.cursor == 0 {
				h.cursor = len(h.authMenu) - 1
			} else {
				h.cursor--
			}
		case "down", "j":
			if h.cursor == len(h.authMenu)-1 {
				h.cursor = 0
			} else {
				h.cursor++
			}
		}
	}
	return h, nil
}

func (h *PreAuthHandler) logo(m *model) bloom.Child {
	themeColor := m.styles.themeColor
	logo := fig.Text("TERMTYPER").
		Font(fonts.LinguaholicShadow3D(), fonts.LinguaholicRounded(), fonts.ANSICompact(), fonts.Mini()).
		Paint(fig.Gradient(lipgloss.Color(themeColor), lipgloss.Color("#ffffff"))).
		Fallback(bloom.Text("TermTyper").Style(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(themeColor))))
	return bloom.Centered(logo)
}

func (h *PreAuthHandler) menuList(m *model) bloom.Child {
	authMenu := h.authMenu
	if len(authMenu) == 0 {
		authMenu = []State{Register{}, Login{}, GuestLogin{}}
	}
	styles := m.styles
	rows := make([]bloom.Child, 0, len(authMenu))
	for i, choice := range authMenu {
		label := reflect.TypeOf(choice).Name()
		if _, ok := choice.(GuestLogin); ok {
			label = "Guest"
		}
		var line string
		if h.cursor == i {
			line = style("> ", styles.themeFunc) + styles.themeFunc(label).Bold().String()
		} else {
			line = "  " + style(label, styles.correct)
		}
		idx := i
		rows = append(rows, bloom.Text(line).NoWrap().On(
			on.Click(on.Msg(preAuthClickMsg{index: idx})),
		))
	}
	return bloom.Column(rows...)
}

func (h *PreAuthHandler) content(m *model) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return bloom.Text("")
	}
	if screen.tooSmall() {
		return bloom.Centered(bloom.Text(screen.tooSmallMessage()))
	}

	styles := m.styles
	logo := h.logo(m)
	tagline := bloom.Centered(bloom.Text(style("a terminal typing test · over SSH or desktop", styles.toEnter)).Truncate())
	menu := h.menuList(m)
	footer := bloom.Centered(bloom.Text(style("↑↓/jk move · enter select · ; settings", styles.toEnter)).Truncate())

	rows := []bloom.Child{
		bloom.Fill(nil),
		logo,
		bloom.Fixed(1, nil),
		tagline,
		bloom.Fixed(2, nil),
		bloom.Centered(menu),
		bloom.Fill(nil),
		footer,
		bloom.Fixed(1, nil),
	}
	return bloom.Column(rows...)
}

func (h *PreAuthHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return ""
	}
	if screen.tooSmall() {
		return screen.Place("")
	}
	return bloom.Render(screen.InnerWidth(), screen.InnerHeight(), h.content(m))
}

func (h *PreAuthHandler) RenderLayout(m *model) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return bloom.Text("")
	}
	if screen.tooSmall() {
		return frameLayout(bloom.Centered(bloom.Text(screen.tooSmallMessage())), m.width, m.height, m.styles)
	}
	return frameLayout(h.content(m), m.width, m.height, m.styles)
}
