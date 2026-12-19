package cmd

import (
	"math"
	"strconv"
	"strings"
	"termtyper/typing"
	"time"

	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type WordCountTestHandler struct {
	*BaseStateHandler
	stopwatch StopWatch
	engine    *typing.Engine
	mainMenu  MainMenuHandler
}

func NewWordCountTestHandler(menu MainMenuHandler) *WordCountTestHandler {
	menu.wordTestWordGenerator.Count = menu.currentUser.Config.Words
	menu.wordTestWordGenerator.Punctuation = menu.currentUser.Config.Punctuation
	return &WordCountTestHandler{
		BaseStateHandler: NewBaseStateHandler(StateWordCountTest),
		stopwatch: StopWatch{
			stopwatch: stopwatch.New(),
			isRunning: false,
		},
		mainMenu: menu,
		engine:   typing.New(menu.wordTestWordGenerator.Generate("Common words")),
	}
}

func (h *WordCountTestHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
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
		case "ctrl+q":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "ctrl+r":
			return NewWordCountTestHandler(h.mainMenu), nil
		case "backspace", "ctrl+backspace", "ctrl+t":
			handleTypingKey(h.engine, msg, h.stopwatch.Elapsed())
		default:
			if isTextKey(msg) {
				if !h.stopwatch.isRunning {
					h.stopwatch.startTime = time.Now()
					commands = append(commands, h.stopwatch.stopwatch.Init())
					h.stopwatch.isRunning = true
				}

				handleTypingKey(h.engine, msg, h.stopwatch.Elapsed())
			}
		}
	}

	if h.engine.Done() {
		results := h.calculateResults(context.model, context)
		return &results, tea.Batch(commands...)
	}

	return h, tea.Batch(commands...)
}

func (h *WordCountTestHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	s := ""
	stopwatchViewSeconds := strconv.FormatFloat(h.stopwatch.Elapsed().Seconds(), 'f', 0, 64) + "s"
	stopwatchView := style(stopwatchViewSeconds, m.styles.themeFunc)
	paragraphView := renderEngineParagraph(h.engine, lineLenLimit, m.styles)
	lines := strings.Split(paragraphView, "\n")
	cursorLine := findCursorLine(lines, h.engine.Cursor())

	linesAroundCursor := strings.Join(getLinesAroundCursor(lines, cursorLine), "\n")

	s += positionVertically(termHeight)
	avgLineLen := averageLineLen(lines)
	indentBy := uint(math.Max(0, float64(termWidth/2-avgLineLen/2)))

	s += m.indent(stopwatchView, indentBy) + "\n\n" + m.indent(linesAroundCursor, indentBy)
	s += "\n\n\n"
	s += lipgloss.PlaceHorizontal(termWidth, lipgloss.Center, style("ctrl+r to restart, ctrl+q to menu", m.styles.toEnter))

	return s
}

func (h *WordCountTestHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateWordCountTest]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}

func (h *WordCountTestHandler) calculateResults(m *model, context *StateContext) ResultsHandler {
	duration := h.stopwatch.Elapsed()
	outcome := h.engine.Outcome(duration)
	wpmChart := NewWPMChartBubble(m.width/2, m.height/2)
	wpmChart.UpdateData(outcome.WPMEachSecond)

	isPunctuation := h.mainMenu.currentUser.Config.Punctuation

	saveTestResult(context, outcome, "words", h.mainMenu.currentUser.Config.Words, isPunctuation)

	return ResultsHandler{
		testType:     "wordcount",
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
