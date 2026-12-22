package game

import (
	"termtyper/internal/game/typing"

	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"
)

type ZenModeHandler struct {
	*BaseStateHandler
	engine    *typing.Engine
	stopwatch StopWatch
	mainMenu  MainMenuHandler
}

func NewZenModeHandler(menu MainMenuHandler) *ZenModeHandler {
	return &ZenModeHandler{
		BaseStateHandler: NewBaseStateHandler(StateZenMode),
		mainMenu:         menu,
		stopwatch: StopWatch{
			stopwatch: stopwatch.New(),
			isRunning: false,
		},
		engine: typing.NewZen(),
	}
}

func (h *ZenModeHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	var commands []tea.Cmd
	switch msg := msg.(type) {
	case stopwatch.StartStopMsg:
		stopwatchUpdate, cmdUpdate := h.stopwatch.stopwatch.Update(msg)
		h.stopwatch.stopwatch = stopwatchUpdate
		commands = append(commands, cmdUpdate)

	case stopwatch.TickMsg:
		stopwatchUpdate, cmdUpdate := h.stopwatch.stopwatch.Update(msg)
		h.stopwatch.stopwatch = stopwatchUpdate
		commands = append(commands, cmdUpdate)

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "ctrl+r":
			return NewZenModeHandler(h.mainMenu), nil
		case "backspace", "ctrl+backspace", "ctrl+t":
			handleTypingKey(h.engine, msg, h.stopwatch.Elapsed())
		default:
			if isTextKey(msg) {
				if !h.stopwatch.isRunning {
					commands = append(commands, h.stopwatch.stopwatch.Init())
					h.stopwatch.isRunning = true
				}

				handleTypingKey(h.engine, msg, h.stopwatch.Elapsed())
			}
		}
	}
	return h, tea.Batch(commands...)
}

func (h *ZenModeHandler) Render(m *model) string {
	header := style(h.stopwatch.stopwatch.View(), m.styles.themeFunc) + "  " + style("zen mode - type freely", m.styles.toEnter)
	footer := style("ctrl+r to restart, esc to menu", m.styles.toEnter)

	content, cursor := NewScreen(m.width, m.height, m.styles).RenderTest(h.engine, header, footer)
	m.cursor = cursor
	return content
}
