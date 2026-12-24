package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"termtyper/internal/game/typing"
	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

type raceEventMsg ports.RaceEvent

type raceTickMsg time.Time

func waitForRaceEvent(inbox <-chan ports.RaceEvent, done <-chan struct{}) tea.Cmd {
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
	raceAISelect
	raceWaiting
	raceCountdown
	raceTyping
	raceDone
)

var aiDifficulties = []struct {
	name string
	wpm  float64
}{
	{"easy", 30},
	{"normal", 50},
	{"expert", 80},
	{"master", 120},
	{"impossible", 250},
}

type RaceHandler struct {
	*BaseStateHandler
	hub   ports.Multiplayer
	inbox chan ports.RaceEvent
	done  <-chan struct{}
	user  *ports.ApplicationUser

	player      ports.RaceSession
	matchmaking bool
	spinner     spinner.Model
	ai          bool
	aiWPM       float64
	aiProgress  int
	aiProgressF float64
	aiLastTick  time.Time
	aiCursor    int
	phase       racePhase
	code        string
	joinCode    string
	message     string

	engine      *typing.Engine
	screen      typingLayout
	startAt     time.Time
	opponent    string
	oppProgress int
	oppWPM      float64
	won         bool
	winner      string
	oppLeft     bool

	outcome typing.TestOutcome
	saved   bool

	raceFx anim.Sequence
}

func NewRaceHandler(hub ports.Multiplayer, inbox chan ports.RaceEvent, done <-chan struct{}, user *ports.ApplicationUser) *RaceHandler {
	return &RaceHandler{
		BaseStateHandler: NewBaseStateHandler(StateRace),
		hub:              hub,
		inbox:            inbox,
		done:             done,
		user:             user,
		phase:            raceMenu,
		spinner:          spinner.New(spinner.WithSpinner(spinner.Dot)),
		raceFx:           anim.NewLoop(1500*time.Millisecond, anim.FPS(30)),
	}
}

func (h *RaceHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	cmd := anim.Update(msg, &h.raceFx)
	next, nextCmd := h.handleMsg(msg, context)
	return next, tea.Batch(nextCmd, cmd)
}

func (h *RaceHandler) handleMsg(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case raceEventMsg:
		return h.applyEvent(ports.RaceEvent(msg), context)
	case raceTickMsg:
		switch h.phase {
		case raceCountdown:
			if time.Now().Before(h.startAt) {
				return h, raceTick()
			}
			h.phase = raceTyping
			if h.ai {
				h.aiLastTick = time.Now()
				return h, raceTick()
			}
			return h, nil
		case raceTyping:
			if h.ai {
				h.advanceAI(context)
				return h, raceTick()
			}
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
			player := h.join()
			if player == nil {
				return h, nil
			}
			h.code = player.Matchmake()
			h.phase = raceWaiting
			return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
		case "c":
			h.matchmaking = false
			player := h.join()
			if player == nil {
				return h, nil
			}
			h.code = player.CreateRoom()
			h.phase = raceWaiting
			return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
		case "j":
			h.phase = raceJoin
			h.joinCode = ""
			h.message = ""
		case "a":
			h.phase = raceAISelect
			h.aiCursor = 0
		}

	case raceAISelect:
		switch key {
		case "esc":
			h.phase = raceMenu
		case "up", "k":
			h.aiCursor = (h.aiCursor - 1 + len(aiDifficulties)) % len(aiDifficulties)
		case "down", "j":
			h.aiCursor = (h.aiCursor + 1) % len(aiDifficulties)
		case "enter":
			return h, h.startAIRace()
		}

	case raceJoin:
		switch key {
		case "esc":
			h.phase = raceMenu
		case "enter":
			player := h.join()
			if player == nil {
				return h, nil
			}
			code, err := player.JoinRoom(h.joinCode)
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
		_, handled := handleTypingKey(h.engine, msg, time.Since(h.startAt))
		if handled {
			elapsed := time.Since(h.startAt)
			if h.engine.Done() {
				h.outcome = h.engine.Outcome(elapsed)
				if h.ai {
					h.endAIRace(context, true)
				} else {
					h.player.Finish(h.outcome.WPM)
					h.phase = raceDone
					h.raceFx.Stop()
				}
			} else if !h.ai {
				h.player.Progress(h.engine.Progress(), h.engine.Outcome(elapsed).WPM)
			}
		}

	case raceDone:
		switch key {
		case "r":
			if h.ai {
				return h, h.startAIRace()
			}
			if h.player == nil {
				return h, nil
			}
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

func (h *RaceHandler) applyEvent(event ports.RaceEvent, context *StateContext) (StateHandler, tea.Cmd) {
	switch event.Kind {
	case ports.RaceWaiting:
		h.code = event.Room
		if h.phase != raceDone {
			h.phase = raceWaiting
		}
		if h.oppLeft {
			h.phase = raceDone
		}
		h.raceFx.Stop()

	case ports.RaceStarted:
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
		return h, tea.Batch(raceTick(), waitForRaceEvent(h.inbox, h.done), h.raceFx.Loop())

	case ports.RaceProgress:
		h.oppProgress = event.OpponentProgress
		h.oppWPM = event.OpponentWPM

	case ports.RaceFinished:
		h.won = event.SelfWon
		h.winner = event.Winner
		h.oppWPM = event.OpponentWPM
		if h.outcome.Duration == 0 && h.engine != nil {
			h.outcome = h.engine.Outcome(time.Since(h.startAt))
		}
		h.persist(context)
		h.phase = raceDone
		h.raceFx.Stop()

	case ports.RaceOpponentLeft:
		h.oppLeft = true
		h.message = "your opponent left"
	}

	return h, tea.Batch(waitForRaceEvent(h.inbox, h.done), h.spinner.Tick)
}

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

func (h *RaceHandler) startAIRace() tea.Cmd {
	difficulty := aiDifficulties[h.aiCursor]

	h.ai = true
	h.aiWPM = difficulty.wpm
	h.aiProgress = 0
	h.aiProgressF = 0
	h.aiLastTick = time.Now()
	h.opponent = "AI · " + difficulty.name
	h.engine = typing.New(h.newTarget())
	h.startAt = time.Now().Add(ports.RaceCountdown)
	h.oppProgress = 0
	h.oppWPM = 0
	h.won = false
	h.winner = ""
	h.oppLeft = false
	h.saved = false
	h.outcome = typing.TestOutcome{}
	h.phase = raceCountdown

	return tea.Batch(raceTick(), h.raceFx.Loop())
}

func (h *RaceHandler) advanceAI(context *StateContext) tea.Cmd {
	now := time.Now()
	dt := now.Sub(h.aiLastTick).Seconds()
	h.aiLastTick = now

	charsPerSecond := h.aiWPM * 5 / 60
	speed := 0.4 + rand.Float64()*1.2 // 0.4x..1.6x, one on average
	if rand.Float64() < 0.08 {
		speed = 0 // a short hesitation
	}

	h.aiProgressF = math.Min(h.aiProgressF+charsPerSecond*dt*speed, float64(len(h.engine.Target())))
	h.aiProgress = int(h.aiProgressF)
	h.oppProgress = h.aiProgress
	h.oppWPM = h.aiWPM

	if h.aiProgress >= len(h.engine.Target()) {
		h.endAIRace(context, false)
	}
	return nil
}

func (h *RaceHandler) endAIRace(context *StateContext, playerWon bool) {
	if h.outcome.Duration == 0 {
		h.outcome = h.engine.Outcome(time.Since(h.startAt))
	}
	h.won = playerWon
	if playerWon {
		h.winner = h.playerName()
	} else {
		h.winner = h.opponent
	}
	h.phase = raceDone
	h.raceFx.Stop()
	h.persist(context)
}

const multiplayerUnavailable = "multiplayer unavailable in the desktop client"

func (h *RaceHandler) join() ports.RaceSession {
	if h.hub == nil {
		h.message = multiplayerUnavailable
		return nil
	}
	if h.player == nil {
		h.player = h.hub.Join(h.playerName(), h.newTarget, h.notify, h.done)
	}
	return h.player
}

func (h *RaceHandler) leave() {
	h.raceFx.Stop()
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

func (h *RaceHandler) notify(event ports.RaceEvent) {
	select {
	case h.inbox <- event:
	default:
	}
}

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
	case raceAISelect:
		return h.renderAISelect(m)
	case raceWaiting:
		return h.renderWaiting(m)
	case raceCountdown, raceTyping:
		return h.renderRace(m)
	default:
		return h.renderResults(m)
	}
}

func (h *RaceHandler) renderMenu(m *model) string {
	var options []string
	for _, option := range []struct{ key, label string }{
		{"m", "quick match"},
		{"c", "create room"},
		{"j", "join room"},
		{"a", "vs ai"},
	} {
		options = append(options, style(option.key, m.styles.themeFunc)+" "+style(option.label, m.styles.correct))
	}

	lines := []string{
		style("1v1 Race", m.styles.themeFunc),
		"",
		strings.Join(options, "   "),
		"",
		style("esc: back", m.styles.toEnter),
	}
	if h.message != "" {
		lines = append(lines, "", style(h.message, m.styles.mistake))
	}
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

func (h *RaceHandler) renderAISelect(m *model) string {
	lines := []string{style("Race the AI", m.styles.themeFunc), ""}
	for i, difficulty := range aiDifficulties {
		label := difficulty.name
		if i == h.aiCursor {
			lines = append(lines, wrapWithCursor(true, style(label, m.styles.themeFunc), m.styles.themeFunc))
		} else {
			lines = append(lines, "  "+style(label, m.styles.correct))
		}
	}
	lines = append(lines, "", style("enter: start · esc: back", m.styles.toEnter))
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

func (h *RaceHandler) header(m *model) string {
	header := h.headerBase(m)
	if h.phase == raceCountdown {
		header = style(fmt.Sprintf("%d", h.countdownRemaining()), m.styles.themeFunc) + "  " + header
	}
	return header
}

func (h *RaceHandler) headerBase(m *model) string {
	return style(fmt.Sprintf("you %d%%", h.selfPercent()), m.styles.themeFunc) +
		"   " + style(fmt.Sprintf("%s %d%%", h.opponent, h.oppPercent()), m.styles.toEnter)
}

func (h *RaceHandler) countdownRemaining() int {
	return max(int(time.Until(h.startAt).Seconds())+1, 1)
}

func (h *RaceHandler) countdownFade() float64 {
	age := float64(h.countdownRemaining()) - time.Until(h.startAt).Seconds()
	return min(max(age/0.4, 0), 1)
}

func (h *RaceHandler) footer(m *model) string {
	return style("you "+raceBar(h.selfPercent()), m.styles.themeFunc) +
		"   " + style(h.opponent+" "+raceBar(h.oppPercent()), m.styles.toEnter)
}

func (h *RaceHandler) SyncLayout(m *model) {
	if h.phase == raceCountdown || h.phase == raceTyping {
		h.screen.sync(m, h.engine)
	}
}

func (h *RaceHandler) RenderLayout(m *model) bloom.Child {
	if h.phase == raceCountdown || h.phase == raceTyping {
		var header bloom.Child
		if h.phase == raceCountdown {
			number := style(fmt.Sprintf("%d", h.countdownRemaining()), m.styles.themeFunc)
			header = bloom.Row(
				bloom.Transition(h.countdownFade(), bloom.Text(number), fx.Fade{}),
				bloom.Text("  "+h.headerBase(m)).Truncate(),
			)
		} else {
			header = bloom.Text(h.header(m)).Truncate()
		}
		frame := h.screen.contentChild(m, header, h.footer(m))
		if h.phase == raceTyping {
			return frameLayoutFx(frame, m.styles, h.raceFx.Float(), fx.Chase{})
		}
		return frameLayout(frame, m.width, m.height, m.styles)
	}
	return frameLayout(bloom.Text(h.Render(m)).NoWrap(), m.width, m.height, m.styles)
}

func (h *RaceHandler) renderRace(m *model) string {
	h.SyncLayout(m)
	return h.screen.render(m, h.header(m), h.footer(m))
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
	return h.engine.Progress() * 100 / len(h.engine.Target())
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
