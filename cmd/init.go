package cmd

import (
	"termtyper/database"
	"termtyper/race"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/muesli/termenv"
)

// resolveColorProfile falls back to the environment when TTY detection finds
// no color support: pipes, multiplexers and SSH sessions still advertise their
// capabilities through TERM/COLORTERM.
func resolveColorProfile(detected termenv.Profile, env []string) termenv.Profile {
	if detected != termenv.Ascii {
		return detected
	}
	return termenvProfile(colorprofile.Env(env))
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
	// Ask the terminal for its real size. SSH clients on Windows can report
	// the console buffer size instead of the visible window, which is much
	// larger; the terminal's own answer arrives as a WindowSizeMsg.
	return tea.Raw("\x1b[18t")
}

func initModel(termProfile termenv.Profile, foregroundColor termenv.Color, width, height int, sess *Session, stores database.Stores, raceHub *race.Hub, raceDone <-chan struct{}) model {
	themeName := "Magenta"
	if sess.User != nil && sess.User.Config != nil && sess.User.Config.Theme != "" {
		themeName = sess.User.Config.Theme
	}
	themeColor := GetThemeColor(themeName)

	m := model{
		width:           width,
		height:          height,
		stores:          stores,
		raceHub:         raceHub,
		raceInbox:       make(chan race.Event, 32),
		raceDone:        raceDone,
		session:         sess,
		termProfile:     termProfile,
		foregroundColor: foregroundColor,
		styles:          createStyles(termProfile, foregroundColor, themeColor),
	}

	m.stateMachine = NewStateMachine()

	return m
}
