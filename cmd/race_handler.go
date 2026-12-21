package cmd

import (
	"fmt"
	"strings"
	"time"

	"termtyper/database"
	"termtyper/race"
	"termtyper/typing"
	"termtyper/words"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// raceEventMsg delivers a hub event into this session's program.
type raceEventMsg race.Event

type raceTickMsg time.Time

// waitForRaceEvent blocks until the hub sends something or the session ends.
func waitForRaceEvent(inbox <-chan race.Event, done <-chan struct{}) tea.Cmd {
	return func() tea.Msg {
		select {
		case event := <-inbox:
			return raceEventMsg(event)
		case <-done:
			return nil
		}
	}
}

func raceTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return raceTickMsg(t) })
}

type racePhase int

const (
	raceMenu racePhase = iota
	raceJoin
	raceWaiting
	raceCountdown
	raceTyping
	raceDone
)

// RaceHandler runs one player's side of a 1v1 race.
type RaceHandler struct {
	*BaseStateHandler
	hub   *race.Hub
	inbox chan race.Event
	done  <-chan struct{}
	user  *database.ApplicationUser

	player      *race.Player
	matchmaking bool
	spinner     spinner.Model
	phase       racePhase
	code        string
	joinCode    string
	message     string

	engine      *typing.Engine
	startAt     time.Time
	opponent    string
	oppProgress int
	oppWPM      float64
	won         bool
	winner      string
	oppLeft     bool

	outcome typing.TestOutcome
	saved   bool
}

func NewRaceHandler(hub *race.Hub, inbox chan race.Event, done <-chan struct{}, user *database.ApplicationUser) *RaceHandler {
	return &RaceHandler{
		BaseStateHandler: NewBaseStateHandler(StateRace),
		hub:              hub,
		inbox:            inbox,
		done:             done,
		user:             user,
		phase:            raceMenu,
		spinner:          spinner.New(spinner.WithSpinner(spinner.Dot)),
	}
}

func (h *RaceHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case raceEventMsg:
		return h.applyEvent(race.Event(msg), context)
	case raceTickMsg:
		if h.phase == raceCountdown {
			if !time.Now().Before(h.startAt) {
				h.phase = raceTyping
				return h, nil
			}
			return h, raceTick()
		}
		return h, nil
	case spinner.TickMsg:
		if h.phase == raceWaiting {
			var cmd tea.Cmd
			h.spinner, cmd = h.spinner.Update(msg)
			return h, cmd
		}
		return h, nil
	case tea.KeyPressMsg:
		return h.handleKey(msg, context)
	}
	return h, nil
}

func (h *RaceHandler) handleKey(msg tea.KeyPressMsg, context *StateContext) (StateHandler, tea.Cmd) {
	key := msg.String()

	switch h.phase {
	case raceMenu:
		switch key {
		case "esc":
			return NewMainMenuHandler(h.user, context.model), nil
		case "m":
			h.matchmaking = true
			h.code = h.join().Matchmake()
			h.phase = raceWaiting
			return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
		case "c":
			h.matchmaking = false
			h.code = h.join().CreateRoom()
			h.phase = raceWaiting
			return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
		case "j":
			h.phase = raceJoin
			h.joinCode = ""
			h.message = ""
		}

	case raceJoin:
		switch key {
		case "esc":
			h.phase = raceMenu
		case "enter":
			code, err := h.join().JoinRoom(h.joinCode)
			if err != nil {
				h.message = err.Error()
				return h, nil
			}
			h.matchmaking = false
			h.code = code
			h.phase = raceWaiting
			return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
		case "backspace":
			if len(h.joinCode) > 0 {
				h.joinCode = h.joinCode[:len(h.joinCode)-1]
			}
		default:
			if len(msg.Text) == 1 {
				h.joinCode += strings.ToUpper(msg.Text)
			}
		}

	case raceWaiting, raceCountdown:
		if key == "esc" {
			h.leave()
			return NewMainMenuHandler(h.user, context.model), nil
		}

	case raceTyping:
		if key == "esc" {
			h.leave()
			return NewMainMenuHandler(h.user, context.model), nil
		}
		if _, handled := handleTypingKey(h.engine, msg, time.Since(h.startAt)); handled {
			elapsed := time.Since(h.startAt)
			if h.engine.Done() {
				h.outcome = h.engine.Outcome(elapsed)
				h.player.Finish(h.outcome.WPM)
				h.phase = raceDone
			} else {
				h.player.Progress(len(h.engine.Input()), h.engine.Outcome(elapsed).WPM)
			}
		}

	case raceDone:
		switch key {
		case "r":
			h.player.Rematch()
			h.phase = raceWaiting
			h.message = "waiting for the rematch..."
			return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
		case "esc":
			h.leave()
			return NewMainMenuHandler(h.user, context.model), nil
		}
	}

	return h, nil
}

// applyEvent folds one hub event into the screen.
func (h *RaceHandler) applyEvent(event race.Event, context *StateContext) (StateHandler, tea.Cmd) {
	switch event.Kind {
	case race.EventWaiting:
		h.code = event.Room
		if h.phase != raceDone {
			h.phase = raceWaiting
		}
		if h.oppLeft {
			h.phase = raceDone
		}

	case race.EventStarted:
		h.code = event.Room
		h.opponent = event.Opponent
		h.startAt = event.StartAt
		h.engine = typing.New(event.Target)
		h.oppProgress = 0
		h.oppWPM = 0
		h.oppLeft = false
		h.won = false
		h.winner = ""
		h.saved = false
		h.outcome = typing.TestOutcome{}
		h.phase = raceCountdown
		return h, tea.Batch(raceTick(), waitForRaceEvent(h.inbox, h.done))

	case race.EventProgress:
		h.oppProgress = event.OpponentProgress
		h.oppWPM = event.OpponentWPM

	case race.EventFinished:
		h.won = event.SelfWon
		h.winner = event.Winner
		h.oppWPM = event.OpponentWPM
		if h.outcome.Duration == 0 && h.engine != nil {
			h.outcome = h.engine.Outcome(time.Since(h.startAt))
		}
		h.persist(context)
		h.phase = raceDone

	case race.EventOpponentLeft:
		h.oppLeft = true
		h.message = "your opponent left"
	}

	return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
}

// persist stores this player's race result once.
func (h *RaceHandler) persist(context *StateContext) {
	if h.saved {
		return
	}
	h.saved = true

	punctuation := false
	if h.user != nil && h.user.Config != nil {
		punctuation = h.user.Config.Punctuation
	}
	saveTestResult(context, h.outcome, "race", 0, punctuation)
}

// join creates the player handle on first use.
func (h *RaceHandler) join() *race.Player {
	if h.player == nil {
		h.player = h.hub.Join(h.playerName(), h.newTarget, h.notify, h.done)
	}
	return h.player
}

func (h *RaceHandler) leave() {
	if h.player != nil {
		h.player.Leave()
		h.player = nil
	}
}

func (h *RaceHandler) playerName() string {
	if h.user == nil {
		return "guest"
	}
	if h.user.DisplayName != "" {
		return h.user.DisplayName
	}
	if h.user.Username != "" {
		return h.user.Username
	}
	return "guest"
}

// notify hands an event to this session without ever blocking the hub.
func (h *RaceHandler) notify(event race.Event) {
	select {
	case h.inbox <- event:
	default:
	}
}

// newTarget makes the shared race words in this player's language.
func (h *RaceHandler) newTarget() []rune {
	gen := words.NewGenerator()
	if h.user != nil && h.user.Config != nil {
		gen.Language = h.user.Config.Language
	}
	gen.Count = 25
	return gen.Generate()
}

func (h *RaceHandler) Render(m *model) string {
	switch h.phase {
	case raceMenu:
		return h.renderMenu(m)
	case raceJoin:
		return h.renderJoin(m)
	case raceWaiting:
		return h.renderWaiting(m)
	case raceCountdown, raceTyping:
		return h.renderRace(m)
	default:
		return h.renderResults(m)
	}
}

func (h *RaceHandler) renderMenu(m *model) string {
	lines := []string{
		style("1v1 Race", m.styles.themeFunc),
		"",
	}
	for _, option := range []struct{ key, label string }{
		{"m", "quick match"},
		{"c", "create room"},
		{"j", "join room"},
	} {
		lines = append(lines, "  "+style(option.key, m.styles.themeFunc)+"  "+style(option.label, m.styles.correct))
	}
	lines = append(lines, "", style("esc: back", m.styles.toEnter))
	return NewScreen(m.width, m.height, m.styles).Place(strings.Join(lines, "\n"))
}

func (h *RaceHandler) renderJoin(m *model) string {
	code := h.joinCode
	if code == "" {
		code = "_"
	}
	lines := []string{
		style("Join a room", m.styles.themeFunc),
		"",
		style("room code", m.styles.toEnter) + "  " + style(code, m.styles.correct),
		"",
		style("enter: join · esc: back", m.styles.toEnter),
	}
	if h.message != "" {
		lines = append(lines, "", style(h.message, m.styles.mistake))
	}
	return NewScreen(m.width, m.height, m.styles).Place(strings.Join(lines, "\n"))
}

func (h *RaceHandler) renderWaiting(m *model) string {
	lines := []string{style("1v1 Race", m.styles.themeFunc), ""}

	if h.matchmaking {
		lines = append(lines, style("looking for an opponent", m.styles.correct)+" "+h.spinner.View())
	} else {
		lines = append(lines,
			style("room code", m.styles.toEnter),
			style(h.code, m.styles.themeFunc),
			"",
			style("share this code to race a friend", m.styles.correct),
			"",
			style("waiting for an opponent", m.styles.correct)+" "+h.spinner.View(),
		)
	}
	lines = append(lines, "", style("esc: leave", m.styles.toEnter))
	if h.message != "" {
		lines = append(lines, "", style(h.message, m.styles.mistake))
	}
	return NewScreen(m.width, m.height, m.styles).Place(strings.Join(lines, "\n"))
}

func (h *RaceHandler) renderRace(m *model) string {
	header := style(fmt.Sprintf("you %d%%", h.selfPercent()), m.styles.themeFunc) +
		"   " + style(fmt.Sprintf("%s %d%%", h.opponent, h.oppPercent()), m.styles.toEnter)

	if h.phase == raceCountdown {
		remaining := int(time.Until(h.startAt).Seconds()) + 1
		if remaining < 1 {
			remaining = 1
		}
		header = style(fmt.Sprintf("%d", remaining), m.styles.themeFunc) + "  " + header
	}

	footer := style("you "+raceBar(h.selfPercent()), m.styles.themeFunc) +
		"   " + style(h.opponent+" "+raceBar(h.oppPercent()), m.styles.toEnter)

	content, cursor := NewScreen(m.width, m.height, m.styles).RenderTest(h.engine, header, footer)
	m.cursor = cursor
	return content
}

func (h *RaceHandler) renderResults(m *model) string {
	lines := []string{style("race over", m.styles.themeFunc), ""}

	switch {
	case h.oppLeft:
		lines = append(lines, style("your opponent left", m.styles.mistake))
	case h.won:
		lines = append(lines, style("you win!", m.styles.themeFunc))
	default:
		lines = append(lines, style(h.winner+" wins", m.styles.mistake))
	}

	lines = append(lines,
		"",
		fmt.Sprintf("you %.1f WPM   %s %.1f WPM", h.outcome.WPM, h.opponent, h.oppWPM),
		"",
		style("r: rematch · esc: exit", m.styles.toEnter),
	)

	return NewScreen(m.width, m.height, m.styles).Place(strings.Join(lines, "\n"))
}

func (h *RaceHandler) selfPercent() int {
	if h.engine == nil || len(h.engine.Target()) == 0 {
		return 0
	}
	return len(h.engine.Input()) * 100 / len(h.engine.Target())
}

func (h *RaceHandler) oppPercent() int {
	if h.engine == nil || len(h.engine.Target()) == 0 {
		return 0
	}
	return h.oppProgress * 100 / len(h.engine.Target())
}

func raceBar(percent int) string {
	const width = 10
	filled := min(max(percent*width/100, 0), width)
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}
