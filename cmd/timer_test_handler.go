package cmd

import (
	"math"
	"strings"
	"termtyper/typing"
	"time"

	"charm.land/bubbles/v2/timer"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type TimerTestHandler struct {
	*BaseStateHandler
	mainMenu MainMenuHandler
	engine   *typing.Engine
	timer    Timer
}

func NewTimerTestHandler(menu MainMenuHandler) *TimerTestHandler {
	testDuration := time.Duration(menu.currentUser.Config.Time) * time.Second
	menu.timerTestWordGenerator.Punctuation = menu.currentUser.Config.Punctuation
	return &TimerTestHandler{
		BaseStateHandler: NewBaseStateHandler(StateTimerTest),
		mainMenu:         menu,
		engine:           typing.New(menu.timerTestWordGenerator.Generate("Common words")),
		timer: Timer{
			timer:     timer.New(testDuration),
			duration:  testDuration,
			isRunning: false,
			timedout:  false,
		},
	}
}

func (h *TimerTestHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	var commands []tea.Cmd
	switch msg := msg.(type) {
	case timer.TickMsg:
		timerUpdate, cmdUpdate := h.timer.timer.Update(msg)
		h.timer.timer = timerUpdate
		commands = append(commands, cmdUpdate)

		if h.timer.timer.Timedout() {
			h.timer.timedout = true

			results := h.calculateResults(context.model, context)
			return &results, tea.Batch(commands...)
		}

	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			if h.ValidateTransition(StateMainMenu, context) {
				return NewMainMenuHandler(context.model.session.User, context.model), nil
			}

		case "ctrl+q":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "ctrl+r":
			return NewTimerTestHandler(h.mainMenu), nil

		case "backspace", "ctrl+backspace", "ctrl+t":
			handleTypingKey(h.engine, msg, h.timer.Elapsed())

		default:
			if isTextKey(msg) {
				if !h.timer.isRunning {
					h.timer.startTime = time.Now()
					commands = append(commands, h.timer.timer.Init())
					h.timer.isRunning = true
				}

				handleTypingKey(h.engine, msg, h.timer.Elapsed())
			}
		}
	}

	return h, tea.Batch(commands...)
}

func (h *TimerTestHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2

	timerView := style(h.timer.timer.View(), m.styles.themeFunc)
	s := ""

	paragraph := renderEngineParagraph(h.engine, lineLenLimit, m.styles)
	lines := strings.Split(paragraph, "\n")
	cursorLine := findCursorLine(lines, h.engine.Cursor())

	linesAroundCursor := strings.Join(getLinesAroundCursor(lines, cursorLine), "\n")

	s += positionVertically(termHeight)
	avgLineLen := averageLineLen(lines)
	indentBy := uint(math.Max(0, float64(termWidth/2-avgLineLen/2)))

	s += m.indent(timerView, indentBy) + "\n\n" + m.indent(linesAroundCursor, indentBy)

	if !h.timer.isRunning {
		s += "\n\n\n"
		s += lipgloss.PlaceHorizontal(termWidth, lipgloss.Center, style("ctrl+r to restart, ctrl+q to menu", m.styles.toEnter))
	}

	return s + "\n"
}

func (h *TimerTestHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateTimerTest]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}

func (h *TimerTestHandler) calculateResults(m *model, context *StateContext) ResultsHandler {
	outcome := h.engine.Outcome(h.timer.duration)
	wpmChart := NewWPMChartBubble(m.width/2, m.height/2)
	wpmChart.UpdateData(outcome.WPMEachSecond)

	isPunctuation := h.mainMenu.currentUser.Config.Punctuation

	saveTestResult(context, outcome, "timer", int(h.timer.duration.Seconds()), isPunctuation)

	return ResultsHandler{
		testType:     "timer",
		outcome:      outcome,
		wordsToEnter: h.engine.Target(),
		testRecord:   h.engine.Record(),
		mainMenu:     h.mainMenu,
		resultsSelection: []string{
			"Next Test",
			"Main Menu",
			"Replay",
		},
		wpmChart: wpmChart,
	}
}
