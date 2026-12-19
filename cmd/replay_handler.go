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

type ReplayHandler struct {
	*BaseStateHandler
	engine            *typing.Engine
	record            []typing.KeyPress
	next              int
	wordsToEnter      []rune
	mainMenu          MainMenuHandler
	testType          string
	stopwatch         StopWatch
	isReplayInProcess bool
	replayDone        bool
	replaySelection   []string
	replayCursor      int
}

func NewReplayHandler(wordsToEnter []rune, record []typing.KeyPress, mainMenu MainMenuHandler, testType string) *ReplayHandler {
	return &ReplayHandler{
		BaseStateHandler:  NewBaseStateHandler(StateReplay),
		engine:            typing.New(wordsToEnter),
		record:            record,
		wordsToEnter:      wordsToEnter,
		mainMenu:          mainMenu,
		testType:          testType,
		isReplayInProcess: false,
		replayDone:        false,
		replaySelection:   []string{"New Test", "Main Menu", "Replay"},
		replayCursor:      0,
		stopwatch: StopWatch{
			stopwatch: stopwatch.New(),
			isRunning: false,
		},
	}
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
					return NewReplayHandler(h.wordsToEnter, h.record, h.mainMenu, h.testType), nil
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
				return NewMainMenuHandler(context.model.session.User, context.model), nil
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

		if h.next < len(h.record) {
			currentKeyPress := h.record[h.next]
			if currentKeyPress.Timestamp <= h.stopwatch.Elapsed().Milliseconds() {
				at := time.Duration(currentKeyPress.Timestamp) * time.Millisecond
				if currentKeyPress.Key == '\b' {
					h.engine.Backspace(at)
				} else {
					h.engine.Apply(currentKeyPress.Key, at)
				}
				h.next++
			}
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

func (h *ReplayHandler) Render(m *model) string {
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

	if h.isReplayInProcess {
		s += lipgloss.PlaceHorizontal(termWidth, lipgloss.Center, style("Replay in progress..", m.styles.toEnter))
	} else if h.replayDone {
		var menuItems []string
		for i, choice := range h.replaySelection {
			choiceShow := style(choice, m.styles.toEnter)
			choiceShow = wrapWithCursor(h.replayCursor == i, choiceShow, m.styles.toEnter)
			menuItems = append(menuItems, choiceShow)
		}
		s += lipgloss.PlaceHorizontal(termWidth, lipgloss.Center, strings.Join(menuItems, " | "))
	} else {
		s += lipgloss.PlaceHorizontal(termWidth, lipgloss.Center, style("Press any key to start Replay", m.styles.toEnter))
	}

	return s
}

func (h *ReplayHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateReplay]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}
