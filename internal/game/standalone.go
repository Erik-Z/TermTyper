package game

import (
	"termtyper/internal/ports"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/termenv"
)

// NewStandaloneModel builds the TUI for a local session that already has an
// identity, starting at the main menu instead of the pre-auth screen. The
// desktop client uses it; terminal and SSH sessions keep NewModel.
func NewStandaloneModel(termProfile termenv.Profile, foregroundColor termenv.Color, width, height int, sess *ports.Session, stores ports.Stores, multiplayer ports.Multiplayer, raceDone <-chan struct{}, backendTick func() tea.Cmd) tea.Model {
	if sess == nil || sess.User == nil {
		return NewModel(termProfile, foregroundColor, width, height, sess, stores, multiplayer, raceDone)
	}
	if sess.User.Config == nil {
		config := ports.DefaultConfig
		sess.User.Config = &config
	}

	m := NewModel(termProfile, foregroundColor, width, height, sess, stores, multiplayer, raceDone).(model)
	m.backendTick = backendTick

	menu := NewMainMenuHandler(sess.User, &m)
	m.stateMachine.currentState = StateMainMenu
	m.stateMachine.handlers[StateMainMenu] = menu
	_ = menu.OnEnter(&StateContext{model: &m})
	return m
}
