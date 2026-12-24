package game

import (
	"fmt"
	"strings"
	"time"

	"termtyper/internal/game/challenge"
	"termtyper/internal/game/stats"
	"termtyper/internal/game/typing"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	"charm.land/bubbles/v2/stopwatch"
	tea "charm.land/bubbletea/v2"
)

const dailyTopLimit = 5

type dailyTickMsg time.Time

func dailyTick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return dailyTickMsg(t) })
}

// DailyHandler is the daily challenge hub: countdown, your attempt and
// yesterday's top results.
type DailyHandler struct {
	*BaseStateHandler
	attempt *ports.DailyEntry
	top     []ports.DailyEntry
	loaded  bool
	err     error
}

func NewDailyHandler() *DailyHandler {
	return &DailyHandler{BaseStateHandler: NewBaseStateHandler(StateDaily)}
}

func (h *DailyHandler) Init() tea.Cmd { return dailyTick() }

func (h *DailyHandler) OnEnter(context *StateContext) tea.Cmd {
	h.loaded = false
	h.err = nil
	h.attempt = nil
	h.top = nil

	m := context.model
	var user *ports.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}
	if user == nil || user.Id <= 0 || m.stores.Daily == nil {
		h.loaded = true
		return nil
	}

	day := challenge.DayIndex(time.Now())
	attempt, err := m.stores.Daily.DailyAttempt(user.Id, day)
	if err != nil {
		h.err = err
		h.loaded = true
		return nil
	}
	h.attempt = attempt
	if top, err := m.stores.Daily.DailyTop(day-1, dailyTopLimit); err == nil {
		h.top = top
	}
	h.loaded = true
	return nil
}

func (h *DailyHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case dailyTickMsg:
		return h, dailyTick()

	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "enter":
			user := context.model.session.User
			if user == nil || user.Id <= 0 || context.model.stores.Daily == nil {
				return h, nil
			}
			if h.err != nil || h.attempt != nil {
				return h, nil
			}
			return NewDailyChallengeHandler(challenge.ForDay(time.Now())), nil
		}
	}
	return h, nil
}

func (h *DailyHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	termWidth, termHeight := screen.InnerWidth(), screen.InnerHeight()
	if termWidth < 1 || termHeight < 1 {
		return ""
	}

	now := time.Now()

	lines := []string{
		style("Daily Challenge", m.styles.themeFunc),
		"",
		style(now.UTC().Format("Monday, January 2 2006"), m.styles.toEnter),
		style("Next challenge in "+formatCountdown(time.Until(challenge.NextReset(now))), m.styles.themeFunc),
		"",
	}

	var user *ports.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}

	canStart := false
	switch {
	case user == nil || user.Id <= 0:
		lines = append(lines, style("Sign in to compete in the daily challenge.", m.styles.toEnter))
	case h.err != nil:
		lines = append(lines, style(h.err.Error(), m.styles.mistake))
	case h.attempt != nil:
		lines = append(lines, style(fmt.Sprintf("You scored %.1f WPM · %.0f%% · +%d XP", h.attempt.WPM, h.attempt.Accuracy, h.attempt.XP), m.styles.correct))
	case !h.loaded:
		lines = append(lines, style("loading...", m.styles.toEnter))
	default:
		canStart = true
		lines = append(lines, style("Press enter to start today's challenge.", m.styles.correct))
	}

	if user != nil && user.Id > 0 {
		lines = append(lines, "", style("Yesterday's top", m.styles.themeFunc))
		if len(h.top) == 0 {
			lines = append(lines, style("  no results", m.styles.toEnter))
		}
		for i, entry := range h.top {
			lines = append(lines, fmt.Sprintf("  %d  %s  %5.1f  %3.0f%%",
				i+1,
				style(profileTruncate(entry.Name, 20), m.styles.correct),
				entry.WPM,
				entry.Accuracy))
		}
	}

	hint := "esc: back"
	if canStart {
		hint = "enter: start · esc: back"
	}
	lines = append(lines, "", style(hint, m.styles.toEnter))

	if len(lines) > termHeight {
		lines = lines[:termHeight]
	}
	return screen.Place(strings.Join(lines, "\n"))
}

func formatCountdown(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", total/3600, (total%3600)/60, total%60)
}

type DailyChallengeHandler struct {
	*BaseStateHandler
	engine    *typing.Engine
	stopwatch StopWatch
	screen    typingLayout
	finished  bool
	outcome   typing.TestOutcome
	xp        int
	saveError string
}

func NewDailyChallengeHandler(passage string) *DailyChallengeHandler {
	return &DailyChallengeHandler{
		BaseStateHandler: NewBaseStateHandler(StateDailyChallenge),
		engine:           typing.New([]rune(passage)),
		stopwatch: StopWatch{
			stopwatch: stopwatch.New(),
			isRunning: false,
		},
	}
}

func (h *DailyChallengeHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	var commands []tea.Cmd

	switch msg := msg.(type) {
	case stopwatch.StartStopMsg:
		update, cmdUpdate := h.stopwatch.stopwatch.Update(msg)
		h.stopwatch.stopwatch = update
		commands = append(commands, cmdUpdate)

	case stopwatch.TickMsg:
		update, cmdUpdate := h.stopwatch.stopwatch.Update(msg)
		h.stopwatch.stopwatch = update
		commands = append(commands, cmdUpdate)

	case tea.KeyPressMsg:
		if msg.String() == "esc" {
			return NewDailyHandler(), nil
		}
		if h.finished {
			if msg.String() == "enter" {
				return NewDailyHandler(), nil
			}
			return h, nil
		}

		if !h.stopwatch.isRunning {
			h.stopwatch.startTime = time.Now()
			commands = append(commands, h.stopwatch.stopwatch.Init())
			h.stopwatch.isRunning = true
		}

		handleTypingKey(h.engine, msg, h.stopwatch.Elapsed())

		if h.engine.Done() {
			h.finish(context)
		}
	}

	return h, tea.Batch(commands...)
}

func (h *DailyChallengeHandler) finish(context *StateContext) {
	elapsed := h.stopwatch.Elapsed()
	h.stopwatch.isRunning = false
	h.finished = true

	h.outcome = h.engine.Outcome(elapsed)
	h.xp = stats.XPForTest(h.outcome.RawInputCount/5, h.outcome.Accuracy)

	user := context.model.session.User
	if user == nil || user.Id <= 0 || context.model.stores.Daily == nil {
		return
	}

	entry := &ports.DailyEntry{
		UserID:   user.Id,
		Day:      challenge.DayIndex(time.Now()),
		WPM:      h.outcome.WPM,
		Accuracy: h.outcome.Accuracy,
		XP:       h.xp,
		Duration: h.outcome.Duration.Seconds(),
		RawChars: h.outcome.RawInputCount,
		Mistakes: h.outcome.MistakesCount,
	}
	if err := context.model.stores.Daily.SaveDailyAttempt(entry); err != nil {
		h.saveError = err.Error()
	}
}

func (h *DailyChallengeHandler) finishedContent(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return ""
	}
	lines := []string{
		style("Daily challenge complete", m.styles.themeFunc),
		"",
		fmt.Sprintf("WPM %.1f · Accuracy %.0f%% · XP +%d", h.outcome.WPM, h.outcome.Accuracy, h.xp),
	}
	if h.saveError != "" {
		lines = append(lines, "", style(h.saveError, m.styles.mistake))
	}
	lines = append(lines, "", style("enter: back to Daily", m.styles.toEnter))
	return screen.Place(strings.Join(lines, "\n"))
}

func (h *DailyChallengeHandler) header(m *model) string {
	return style(h.stopwatch.stopwatch.View(), m.styles.themeFunc)
}

func (h *DailyChallengeHandler) footer(m *model) string {
	return style("esc: back · type the passage exactly", m.styles.toEnter)
}

func (h *DailyChallengeHandler) SyncLayout(m *model) {
	if !h.finished {
		h.screen.sync(m, h.engine)
	}
}

func (h *DailyChallengeHandler) RenderLayout(m *model) bloom.Child {
	if h.finished {
		return frameLayout(bloom.Text(h.finishedContent(m)).NoWrap(), m.width, m.height, m.styles)
	}
	return frameLayout(h.screen.content(m, h.header(m), h.footer(m)), m.width, m.height, m.styles)
}

func (h *DailyChallengeHandler) Render(m *model) string {
	if h.finished {
		return h.finishedContent(m)
	}
	h.SyncLayout(m)
	return h.screen.render(m, h.header(m), h.footer(m))
}
