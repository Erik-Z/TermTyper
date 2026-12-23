package game

import (
	"strconv"
	"strings"
	"termtyper/internal/game/typing"
	"time"

	"bloomfx.dev/bloom"
	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"
)

type ReplayHandler struct {
	*BaseStateHandler
	engine            *typing.Engine
	screen            typingLayout
	record            []typing.KeyPress
	next              int
	wordsToEnter      []rune
	mainMenu          MainMenuHandler
	testType          string
	back              StateHandler
	stopwatch         StopWatch
	isReplayInProcess bool
	replayDone        bool
	replaySelection   []string
	replayCursor      int
}

func NewReplayHandler(wordsToEnter []rune, record []typing.KeyPress, mainMenu MainMenuHandler, testType string, back StateHandler) *ReplayHandler {
	return &ReplayHandler{
		BaseStateHandler:  NewBaseStateHandler(StateReplay),
		engine:            typing.New(wordsToEnter),
		record:            record,
		wordsToEnter:      wordsToEnter,
		mainMenu:          mainMenu,
		testType:          testType,
		back:              back,
		isReplayInProcess: false,
		replayDone:        false,
		replaySelection:   []string{"New Test", "Main Menu", "Replay"},
		replayCursor:      0,
		stopwatch: StopWatch{
			stopwatch: stopwatch.New(stopwatch.WithInterval(16 * time.Millisecond)),
			isRunning: false,
		},
	}
}

func (h *ReplayHandler) leaveReplay(context *StateContext) StateHandler {
	if h.back != nil {
		return h.back
	}
	return NewMainMenuHandler(context.model.session.User, context.model)
}

func (h *ReplayHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	var commands []tea.Cmd

	if h.replayDone {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			switch msg.String() {
			case "enter":
				switch h.replaySelection[h.replayCursor] {
				case "Replay":
					return NewReplayHandler(h.wordsToEnter, h.record, h.mainMenu, h.testType, h.back), nil
				case "New Test":
					switch h.testType {
					case "timer":
						return NewTimerTestHandler(h.mainMenu), nil
					case "wordcount":
						return NewWordCountTestHandler(h.mainMenu), nil
					}

				case "Main Menu":
					return NewMainMenuHandler(context.model.session.User, context.model), nil
				}
			case "left", "h":
				if h.replayCursor == 0 {
					h.replayCursor = len(h.replaySelection) - 1
				} else {
					h.replayCursor--
				}
			case "right", "l":
				if h.replayCursor == len(h.replaySelection)-1 {
					h.replayCursor = 0
				} else {
					h.replayCursor++
				}
			case "esc":
				return h.leaveReplay(context), nil
			}
		}
		return h, nil
	}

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
		if msg.String() == "esc" {
			return h.leaveReplay(context), nil
		}
		if !h.isReplayInProcess {
			h.isReplayInProcess = true
		}
	}

	if h.isReplayInProcess {
		if !h.stopwatch.isRunning && h.next < len(h.record) {
			h.stopwatch.startTime = time.Now()
			commands = append(commands, h.stopwatch.stopwatch.Init())
			h.stopwatch.isRunning = true
		}

		// Catch up on every key that is due, not just one per tick: the
		// stopwatch ticks coarsely and delayed ticks must not slow the replay.
		elapsed := h.stopwatch.Elapsed().Milliseconds()
		for h.next < len(h.record) && h.record[h.next].Timestamp <= elapsed {
			currentKeyPress := h.record[h.next]
			at := time.Duration(currentKeyPress.Timestamp) * time.Millisecond
			if currentKeyPress.Key == '\b' {
				h.engine.Backspace(at)
			} else {
				h.engine.Apply(currentKeyPress.Key, at)
			}
			h.next++
		}

		if h.next == len(h.record) {
			h.isReplayInProcess = false
			h.replayDone = true

			commands = append(commands, h.stopwatch.stopwatch.Stop())
			h.stopwatch.isRunning = false
		}
	}
	return h, tea.Batch(commands...)
}

func (h *ReplayHandler) header(m *model) string {
	return style(strconv.FormatFloat(h.stopwatch.Elapsed().Seconds(), 'f', 0, 64)+"s", m.styles.themeFunc)
}

func (h *ReplayHandler) footer(m *model) string {
	if h.isReplayInProcess {
		return style("Replay in progress..", m.styles.toEnter)
	}
	if h.replayDone {
		var menuItems []string
		for i, choice := range h.replaySelection {
			choiceShow := style(choice, m.styles.toEnter)
			choiceShow = wrapWithCursor(h.replayCursor == i, choiceShow, m.styles.toEnter)
			menuItems = append(menuItems, choiceShow)
		}
		return strings.Join(menuItems, " | ")
	}
	return style("Press any key to start Replay", m.styles.toEnter)
}

func (h *ReplayHandler) SyncLayout(m *model) { h.screen.sync(m, h.engine) }

func (h *ReplayHandler) RenderLayout(m *model) bloom.Child {
	return frameLayout(h.screen.content(m, h.header(m), h.footer(m)), m.width, m.height, m.styles)
}

func (h *ReplayHandler) Render(m *model) string {
	h.SyncLayout(m)
	return h.screen.render(m, h.header(m), h.footer(m))
}
