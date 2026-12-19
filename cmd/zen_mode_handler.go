package cmd

import (
	"strings"
	"termtyper/typing"

	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
			if h.ValidateTransition(StateMainMenu, context) {
				return NewMainMenuHandler(context.model.session.User, context.model), nil
			}
		case "ctrl+w":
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
	s := ""
	termWidth, termHeight := m.width-2, m.height-2

	stopwatchView := style(h.stopwatch.stopwatch.View(), m.styles.themeFunc)
	paragraphView := renderEngineZenParagraph(h.engine, lineLenLimit, m.styles)
	lines := strings.Split(paragraphView, "\n")

	cursorLine := findCursorLine(lines, h.engine.Cursor())
	linesAroundCursor := strings.Join(getLinesAroundCursor(lines, cursorLine), "\n")
	s += positionVertically(termHeight)

	s += stopwatchView + "\n\n" + linesAroundCursor
	if !h.stopwatch.isRunning {
		s += "\n\n\n"
		s += style("ctrl+r to restart, ctrl+q to menu", m.styles.toEnter)
	}
	centeredText := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center+lipgloss.Position(termHeight/2), s)

	return centeredText
}

func (h *ZenModeHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateZenMode]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}
