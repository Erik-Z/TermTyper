package game

import (
	"termtyper/internal/ports"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/muesli/termenv"
)

// ResolveColorProfile falls back to the environment when TTY detection finds
// no color support: pipes, multiplexers and SSH sessions still advertise their
// capabilities through TERM/COLORTERM.
func ResolveColorProfile(detected termenv.Profile, env []string) termenv.Profile {
	if detected != termenv.Ascii {
		return detected
	}
	return TermenvProfile(colorprofile.Env(env))
}

// TermenvProfile converts a detected color profile to the termenv equivalent.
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
	if m.backendTick != nil {
		return tea.Batch(tea.Raw("\x1b[18t"), m.backendTick())
	}
	// Ask the terminal for its real size. SSH clients on Windows can report
	// the console buffer size instead of the visible window, which is much
	// larger; the terminal's own answer arrives as a WindowSizeMsg.
	return tea.Raw("\x1b[18t")
}

// NewModel builds the TUI for one session. stores and multiplayer are the
// backend's adapters; raceDone closes when the session ends.
func NewModel(termProfile termenv.Profile, foregroundColor termenv.Color, width, height int, sess *ports.Session, stores ports.Stores, multiplayer ports.Multiplayer, raceDone <-chan struct{}) tea.Model {
	themeName := "Magenta"
	if sess.User != nil && sess.User.Config != nil && sess.User.Config.Theme != "" {
		themeName = sess.User.Config.Theme
	}
	themeColor := GetThemeColor(themeName)

	m := model{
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

	m.stateMachine = NewStateMachine()

	return m
}
