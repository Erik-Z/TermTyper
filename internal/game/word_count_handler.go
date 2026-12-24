package game

import (
	"strconv"
	"termtyper/internal/game/typing"
	"time"

	"bloomfx.dev/bloom"
	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"
)

type WordCountTestHandler struct {
	*BaseStateHandler
	stopwatch      StopWatch
	engine         *typing.Engine
	mainMenu       MainMenuHandler
	screen         typingLayout
	failed         bool
	wordHasMistake bool
}

func NewWordCountTestHandler(menu MainMenuHandler) *WordCountTestHandler {
	menu.wordTestWordGenerator.Count = menu.currentUser.Config.Words
	menu.wordTestWordGenerator.Punctuation = menu.currentUser.Config.Punctuation
	menu.wordTestWordGenerator.Language = menu.currentUser.Config.Language
	return &WordCountTestHandler{
		BaseStateHandler: NewBaseStateHandler(StateWordCountTest),
		stopwatch: StopWatch{
			stopwatch: stopwatch.New(),
			isRunning: false,
		},
		mainMenu: menu,
		engine:   typing.New(menu.wordTestWordGenerator.Generate()),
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

				res, ok := handleTypingKey(h.engine, msg, h.stopwatch.Elapsed())
				if ok {
					if res.Mistake {
						h.wordHasMistake = true
					}
					diff := difficulty(h.mainMenu.currentUser.Config)
					if diff == "master" && res.Mistake {
						h.failed = true
						results := h.calculateResults(context.model, context)
						return &results, tea.Batch(commands...)
					}
					if res.WordDone {
						if diff == "expert" && h.wordHasMistake {
							h.failed = true
							results := h.calculateResults(context.model, context)
							return &results, tea.Batch(commands...)
						}
						h.wordHasMistake = false
					}
				}
			}
		}
	}

	if h.engine.Done() {
		results := h.calculateResults(context.model, context)
		return &results, tea.Batch(commands...)
	}

	return h, tea.Batch(commands...)
}

func (h *WordCountTestHandler) header(m *model) string {
	return style(strconv.FormatFloat(h.stopwatch.Elapsed().Seconds(), 'f', 0, 64)+"s", m.styles.themeFunc)
}

func (h *WordCountTestHandler) footer(m *model) string {
	return style("ctrl+r to restart, esc to menu", m.styles.toEnter)
}

func (h *WordCountTestHandler) SyncLayout(m *model) { h.screen.sync(m, h.engine) }

func (h *WordCountTestHandler) RenderLayout(m *model) bloom.Child {
	return frameLayout(h.screen.content(m, h.header(m), h.footer(m)), m.width, m.height, m.styles)
}

func (h *WordCountTestHandler) Render(m *model) string {
	h.SyncLayout(m)
	return h.screen.render(m, h.header(m), h.footer(m))
}

func (h *WordCountTestHandler) calculateResults(m *model, context *StateContext) ResultsHandler {
	duration := h.stopwatch.Elapsed()
	outcome := h.engine.Outcome(duration)
	outcome.Failed = h.failed
	wpmChart := NewWPMChartBubble(m.width/2, m.height/2)
	wpmChart.UpdateData(outcome.WPMEachSecond)

	isPunctuation := h.mainMenu.currentUser.Config.Punctuation

	saveTestResult(context, outcome, "words", h.mainMenu.currentUser.Config.Words, isPunctuation)

	return ResultsHandler{
		BaseStateHandler: NewBaseStateHandler(StateResults),
		testType:         "wordcount",
		outcome:          outcome,
		wordsToEnter:     h.engine.Target(),
		testRecord:       h.engine.Record(),
		mainMenu:         h.mainMenu,
		resultsSelection: []string{
			"Next Test",
			"Main Menu",
			"Replay",
		},
		wpmChart: wpmChart,
	}
}
