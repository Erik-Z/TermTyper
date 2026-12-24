package game

import (
	"termtyper/internal/game/typing"
	"termtyper/internal/ports"
	"time"

	"bloomfx.dev/bloom"
	"charm.land/bubbles/v2/timer"
	tea "charm.land/bubbletea/v2"
)

type TimerTestHandler struct {
	*BaseStateHandler
	mainMenu       MainMenuHandler
	engine         *typing.Engine
	timer          Timer
	screen         typingLayout
	failed         bool
	wordHasMistake bool
}

func NewTimerTestHandler(menu MainMenuHandler) *TimerTestHandler {
	testDuration := time.Duration(menu.currentUser.Config.Time) * time.Second
	menu.timerTestWordGenerator.Punctuation = menu.currentUser.Config.Punctuation
	menu.timerTestWordGenerator.Language = menu.currentUser.Config.Language
	return &TimerTestHandler{
		BaseStateHandler: NewBaseStateHandler(StateTimerTest),
		mainMenu:         menu,
		engine:           typing.New(menu.timerTestWordGenerator.Generate()),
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

				res, ok := handleTypingKey(h.engine, msg, h.timer.Elapsed())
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

	return h, tea.Batch(commands...)
}

func (h *TimerTestHandler) header(m *model) string {
	return style(h.timer.timer.View(), m.styles.themeFunc)
}

func (h *TimerTestHandler) footer(m *model) string {
	return style("ctrl+r to restart, esc to menu", m.styles.toEnter)
}

func (h *TimerTestHandler) SyncLayout(m *model) { h.screen.sync(m, h.engine) }

func (h *TimerTestHandler) RenderLayout(m *model) bloom.Child {
	return frameLayout(h.screen.content(m, h.header(m), h.footer(m)), m.width, m.height, m.styles)
}

func (h *TimerTestHandler) Render(m *model) string {
	h.SyncLayout(m)
	return h.screen.render(m, h.header(m), h.footer(m))
}

func (h *TimerTestHandler) calculateResults(m *model, context *StateContext) ResultsHandler {
	outcome := h.engine.Outcome(h.timer.Elapsed())
	outcome.Failed = h.failed
	wpmChart := NewWPMChartBubble(m.width/2, m.height/2)
	wpmChart.UpdateData(outcome.WPMEachSecond)

	isPunctuation := h.mainMenu.currentUser.Config.Punctuation

	saveTestResult(context, outcome, "timer", int(h.timer.duration.Seconds()), isPunctuation)

	return ResultsHandler{
		BaseStateHandler: NewBaseStateHandler(StateResults),
		testType:         "timer",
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

func difficulty(cfg *ports.UserConfig) string {
	if cfg == nil || cfg.Difficulty == "" {
		return "normal"
	}
	return cfg.Difficulty
}

func (h *TimerTestHandler) difficulty() string { return difficulty(h.mainMenu.currentUser.Config) }
