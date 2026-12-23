package game

import (
	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

type StateHandler interface {
	HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd)

	Render(m *model) string

	GetStateType() StateType
}

// Enterable is implemented by handlers that need to prepare when the machine
// installs them: load data, start ticks, reset a page. The returned command is
// batched with the transition's own command.
type Enterable interface {
	OnEnter(context *StateContext) tea.Cmd
}

// LayoutHandler is a StateHandler whose screen is a bloom layout instead of a
// string, so bloom can place the terminal cursor from the layout.
type LayoutHandler interface {
	RenderLayout(m *model) bloom.Child
}

// LayoutSyncer is implemented by layout handlers whose view state follows the
// engine: it is called after each update, before the next view.
type LayoutSyncer interface {
	SyncLayout(m *model)
}

type StateContext struct {
	model *model
}

type BaseStateHandler struct {
	stateType StateType
}

func (h *BaseStateHandler) GetStateType() StateType {
	return h.stateType
}

func (h *BaseStateHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	return nil, nil // Base implementation does nothing, should be overridden
}

func (h *BaseStateHandler) Render(m *model) string {
	return "" // Base implementation returns empty string, should be overridden
}

func NewBaseStateHandler(stateType StateType) *BaseStateHandler {
	return &BaseStateHandler{
		stateType: stateType,
	}
}
