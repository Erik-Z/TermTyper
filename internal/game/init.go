package game

import (
	"image/color"
	"termtyper/internal/ports"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/muesli/termenv"
)

func ResolveColorProfile(detected termenv.Profile, env []string) termenv.Profile {
	if detected != termenv.Ascii {
		return detected
	}
	return TermenvProfile(colorprofile.Env(env))
}

func TermenvProfile(p colorprofile.Profile) termenv.Profile {
	switch p {
	case colorprofile.TrueColor:
		return termenv.TrueColor
	case colorprofile.ANSI256:
		return termenv.ANSI256
	case colorprofile.ANSI:
		return termenv.ANSI
	default:
		return termenv.Ascii
	}
}

// NewGuestUser returns a guest identity with its own config, so a guest's
// settings never mutate the shared default.
func NewGuestUser() *ports.ApplicationUser {
	config := ports.DefaultConfig
	return &ports.ApplicationUser{
		Id:       -1,
		Username: "Guest",
		Config:   &config,
	}
}

func createStyles(termProfile termenv.Profile, foregroundColor termenv.Color, themeColor string) Styles {
	return Styles{
		correct: func(str string) termenv.Style {
			return termenv.String(str).Foreground(foregroundColor)
		},
		toEnter: func(str string) termenv.Style {
			return termenv.String(str).Foreground(foregroundColor).Faint()
		},
		mistake: func(str string) termenv.Style {
			// Underline as well as red: the meaning must survive without color.
			return termenv.String(str).Foreground(termProfile.Color("1")).Underline()
		},
		themeFunc: func(str string) termenv.Style {
			return termenv.String(str).Foreground(termProfile.Color(themeColor))
		},
		themeColor: themeColor,
	}
}

func getTermProfile(m *model) termenv.Profile {
	return m.termProfile
}

func getForegroundColor(m *model) termenv.Color {
	return m.foregroundColor
}

func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.Raw("\x1b[18t")}
	if m.ui != nil {
		// Ask the terminal for its colors, for bloom's color-blending effects.
		cmds = append(cmds, m.ui.Init())
	}
	if m.backendTick != nil {
		cmds = append(cmds, m.backendTick())
	}
	return tea.Batch(cmds...)
}

type ModelOption func(*model)

func WithScreenColors(fg, bg color.Color) ModelOption {
	return func(m *model) {
		if m.ui != nil {
			m.ui.SetColors(fg, bg)
		}
	}
}

func NewModel(termProfile termenv.Profile, foregroundColor termenv.Color, width, height int, sess *ports.Session, stores ports.Stores, multiplayer ports.Multiplayer, raceDone <-chan struct{}, opts ...ModelOption) tea.Model {
	ui := bloom.New()
	themeName := "Magenta"
	if sess.User != nil && sess.User.Config != nil && sess.User.Config.Theme != "" {
		themeName = sess.User.Config.Theme
	}
	themeColor := GetThemeColor(themeName)

	m := model{
		ui:              ui,
		paletteAnim:     anim.NewPresence(anim.Duration(150 * time.Millisecond)),
		width:           width,
		height:          height,
		stores:          stores,
		raceHub:         multiplayer,
		raceInbox:       make(chan ports.RaceEvent, 32),
		raceDone:        raceDone,
		session:         sess,
		termProfile:     termProfile,
		foregroundColor: foregroundColor,
		styles:          createStyles(termProfile, foregroundColor, themeColor),
	}
	for _, opt := range opts {
		opt(&m)
	}

	m.stateMachine = NewStateMachine()

	return m
}
