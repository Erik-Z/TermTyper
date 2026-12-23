package game

import (
	"termtyper/internal/ports"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/termenv"
)

func NewStandaloneModel(termProfile termenv.Profile, foregroundColor termenv.Color, width, height int, sess *ports.Session, stores ports.Stores, multiplayer ports.Multiplayer, raceDone <-chan struct{}, backendTick func() tea.Cmd, opts ...ModelOption) tea.Model {
	if sess == nil || sess.User == nil {
		return NewModel(termProfile, foregroundColor, width, height, sess, stores, multiplayer, raceDone, opts...)
	}
	if sess.User.Config == nil {
		config := ports.DefaultConfig
		sess.User.Config = &config
	}

	m := NewModel(termProfile, foregroundColor, width, height, sess, stores, multiplayer, raceDone, opts...).(model)
	m.backendTick = backendTick

	menu := NewMainMenuHandler(sess.User, &m)
	m.stateMachine.currentState = StateMainMenu
	m.stateMachine.handlers[StateMainMenu] = menu
	_ = menu.OnEnter(&StateContext{model: &m})
	return m
}
