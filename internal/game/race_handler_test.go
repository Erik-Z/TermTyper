package game

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"termtyper/internal/game/typing"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom/anim"
	tea "charm.land/bubbletea/v2"
)

type fakeMultiplayer struct{}

func (fakeMultiplayer) Join(name string, newTarget func() []rune, notify func(ports.RaceEvent), done <-chan struct{}) ports.RaceSession {
	return fakeRaceSession{}
}

type fakeRaceSession struct{}

func (fakeRaceSession) Matchmake() string                    { return "ABCD" }
func (fakeRaceSession) CreateRoom() string                   { return "ABCD" }
func (fakeRaceSession) JoinRoom(code string) (string, error) { return "", fmt.Errorf("no such room") }
func (fakeRaceSession) Progress(typed int, wpm float64)      {}
func (fakeRaceSession) Finish(wpm float64)                   {}
func (fakeRaceSession) Rematch()                             {}
func (fakeRaceSession) Leave()                               {}

func raceTestHandler(t *testing.T) (*RaceHandler, *model, chan ports.RaceEvent) {
	t.Helper()

	inbox := make(chan ports.RaceEvent, 32)
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: profileTestUser()},
		styles:  testStyles(),
		stores:  ports.Stores{History: &fakeHistoryStore{}},
	}
	return NewRaceHandler(fakeMultiplayer{}, inbox, nil, m.session.User), m, inbox
}

func TestRaceCountdownNumberFadesIn(t *testing.T) {
	m := typingTestModel(80, 24)
	h := NewRaceHandler(fakeMultiplayer{}, make(chan ports.RaceEvent, 1), nil, m.session.User)
	h.phase = raceCountdown
	h.engine = typing.New([]rune("hello world"))

	h.startAt = time.Now().Add(2990 * time.Millisecond)
	plain := dropAnsiCodes(m.ui.View(m.width, m.height, h.RenderLayout(m)).Content)
	if strings.Contains(plain, "3  you") {
		t.Errorf("countdown number should be faded out at first:\n%s", plain)
	}
	if !strings.Contains(plain, "you 0%") {
		t.Errorf("header missing behind the faded number:\n%s", plain)
	}

	// Half a second into its second, the number has fully faded in.
	h.startAt = time.Now().Add(2500 * time.Millisecond)
	plain = dropAnsiCodes(m.ui.View(m.width, m.height, h.RenderLayout(m)).Content)
	if !strings.Contains(plain, "3  you") {
		t.Errorf("countdown number should have faded in:\n%s", plain)
	}
}

func TestRaceChaseLoopRunsAndStops(t *testing.T) {
	m := typingTestModel(80, 24)
	h := NewRaceHandler(fakeMultiplayer{}, make(chan ports.RaceEvent, 1), nil, m.session.User)
	context := &StateContext{model: m}
	h.phase = raceTyping
	h.engine = typing.New([]rune("hello world"))

	if cmd := h.startAIRace(); cmd == nil {
		t.Fatal("starting a race should start its motion loop")
	}

	cmd := h.raceFx.Loop()
	if !h.raceFx.Animating() {
		t.Fatal("the chase loop should be running")
	}
	fed := false
	for _, msg := range runMsgCmds(cmd) {
		if _, ok := msg.(anim.FrameMsg); !ok {
			continue
		}
		fed = true
		_, next := h.HandleInput(msg, context)
		if next == nil {
			t.Error("the loop should schedule its next frame")
		}
		break
	}
	if !fed {
		t.Fatal("no animation frame from the race loop")
	}

	h.endAIRace(context, true)
	if h.raceFx.Animating() {
		t.Error("the loop should stop when the race ends")
	}

	// The chase sits on the frame border while typing, and nowhere else.
	if plain := dropAnsiCodes(m.ui.View(m.width, m.height, h.RenderLayout(m)).Content); plain == "" {
		t.Error("race view empty")
	}
}

func TestRaceMenuRendersOptions(t *testing.T) {
	h, m, _ := raceTestHandler(t)

	plain := dropAnsiCodes(h.Render(m))
	for _, want := range []string{"1v1 Race", "quick match", "create room", "join room", "esc: back"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
}

func TestRaceMatchmakeWaitsInARoom(t *testing.T) {
	h, m, _ := raceTestHandler(t)

	h.HandleInput(keyPress('m', "m"), &StateContext{model: m})

	if h.phase != raceWaiting {
		t.Fatalf("phase = %v, want raceWaiting", h.phase)
	}
	if len(h.code) != 4 {
		t.Errorf("room code = %q, want four letters", h.code)
	}
	plain := dropAnsiCodes(h.Render(m))
	if !strings.Contains(plain, "looking for an opponent") {
		t.Errorf("quick match should show a searching screen:\n%s", plain)
	}
	if strings.Contains(plain, "room code") {
		t.Errorf("quick match should not show a room code:\n%s", plain)
	}
}

func TestRaceCreateRoomShowsTheCode(t *testing.T) {
	h, m, _ := raceTestHandler(t)

	h.HandleInput(keyPress('c', "c"), &StateContext{model: m})

	plain := dropAnsiCodes(h.Render(m))
	if !strings.Contains(plain, "room code") || !strings.Contains(plain, h.code) {
		t.Errorf("create room should show the code %q:\n%s", h.code, plain)
	}
}

func TestRaceCountdownThenTyping(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	context := &StateContext{model: m}

	h.HandleInput(keyPress('m', "m"), context)
	h.HandleInput(raceEventMsg(ports.RaceEvent{
		Kind:     ports.RaceStarted,
		Room:     h.code,
		Opponent: "bob",
		Target:   []rune("hi"),
		StartAt:  time.Now().Add(-time.Second),
	}), context)

	if h.phase != raceCountdown {
		t.Fatalf("phase = %v, want raceCountdown", h.phase)
	}

	h.HandleInput(raceTickMsg(time.Now()), context)
	if h.phase != raceTyping {
		t.Fatalf("phase = %v, want raceTyping after the countdown elapsed", h.phase)
	}

	h.HandleInput(keyPress('h', "h"), context)
	if got := string(h.engine.Input()); got != "h" {
		t.Errorf("input = %q, want h", got)
	}
}

func TestRaceProgressEventUpdatesOpponent(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	context := &StateContext{model: m}

	h.HandleInput(raceEventMsg(ports.RaceEvent{
		Kind:     ports.RaceStarted,
		Opponent: "bob",
		Target:   []rune("hello"),
		StartAt:  time.Now(),
	}), context)
	h.HandleInput(raceEventMsg(ports.RaceEvent{Kind: ports.RaceProgress, OpponentProgress: 3, OpponentWPM: 55}), context)

	if h.oppProgress != 3 || h.oppWPM != 55 {
		t.Errorf("opponent = (%d, %v), want (3, 55)", h.oppProgress, h.oppWPM)
	}
	if plain := dropAnsiCodes(h.Render(m)); !strings.Contains(plain, "bob 60%") {
		t.Errorf("race view should show the opponent's progress:\n%s", plain)
	}
}

func TestRacePersistsResultOnce(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	store := m.stores.History.(*fakeHistoryStore)
	h.outcome = typing.TestOutcome{WPM: 70, Accuracy: 95, Duration: time.Second, RawInputCount: 30}
	context := &StateContext{model: m}

	h.persist(context)
	h.persist(context)

	if len(store.saved) != 1 {
		t.Fatalf("saved %d records, want 1", len(store.saved))
	}
	if store.saved[0].TestType != "race" || store.saved[0].WPM != 70 {
		t.Errorf("saved record = %+v", store.saved[0])
	}
}

func TestRaceEscLeavesToMenu(t *testing.T) {
	h, m, _ := raceTestHandler(t)

	next, _ := h.HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next.GetStateType() != StateMainMenu {
		t.Errorf("esc moved to state %d, want StateMainMenu", next.GetStateType())
	}
}

func TestRaceJoinUnknownRoomShowsError(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	context := &StateContext{model: m}

	h.HandleInput(keyPress('j', "j"), context)
	for _, r := range "ZZZZ" {
		h.HandleInput(keyPress(r, string(r)), context)
	}
	h.HandleInput(keyPress(tea.KeyEnter, ""), context)

	if !strings.Contains(h.message, "no such room") {
		t.Errorf("message = %q, want the no-such-room error", h.message)
	}
	if h.phase != raceJoin {
		t.Errorf("phase = %v, want to stay on the join screen", h.phase)
	}
}

func TestRaceScreensFit(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		h, m, _ := raceTestHandler(t)
		m.width, m.height = size[0], size[1]

		phases := []string{}
		phases = append(phases, h.Render(m))

		h.phase = raceWaiting
		h.code = "ABCD"
		phases = append(phases, h.Render(m))

		h.phase = raceJoin
		h.joinCode = "ABCD"
		phases = append(phases, h.Render(m))

		h.phase = raceDone
		h.opponent = "bob"
		h.winner = "bob"
		phases = append(phases, h.Render(m))

		for i, out := range phases {
			for lineNo, line := range strings.Split(dropAnsiCodes(out), "\n") {
				if w := len([]rune(line)); w > m.width-2 {
					t.Errorf("%dx%d phase %d line %d width %d > %d", size[0], size[1], i, lineNo, w, m.width-2)
				}
			}
		}
	}
}

func TestRaceAIDifficultySelect(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	context := &StateContext{model: m}

	h.HandleInput(keyPress('a', "a"), context)
	if h.phase != raceAISelect {
		t.Fatalf("phase = %v, want raceAISelect", h.phase)
	}

	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	h.HandleInput(keyPress(tea.KeyDown, ""), context) // expert
	h.HandleInput(keyPress(tea.KeyEnter, ""), context)

	if !h.ai || h.aiWPM != 80 {
		t.Errorf("ai = %v at %v wpm, want expert (80)", h.ai, h.aiWPM)
	}
	if h.phase != raceCountdown {
		t.Errorf("phase = %v, want raceCountdown", h.phase)
	}
}

func TestRaceAITypesAtItsAverageSpeed(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	context := &StateContext{model: m}

	h.ai = true
	h.aiWPM = 250
	h.engine = typing.New([]rune(strings.Repeat("a", 400)))
	h.startAt = time.Now()
	h.phase = raceTyping

	// Five seconds of 50ms ticks.
	for i := 0; i < 100; i++ {
		h.aiLastTick = time.Now().Add(-50 * time.Millisecond)
		h.advanceAI(context)
	}

	// 250 WPM is about 20.8 chars/s, so about 104 in five seconds; the speed
	// varies per tick, so check a wide band.
	if h.aiProgress < 65 || h.aiProgress > 145 {
		t.Errorf("aiProgress = %d after five seconds at 250 WPM, want roughly 104", h.aiProgress)
	}
}

func TestRaceAIFinishingEndsTheRace(t *testing.T) {
	h, m, _ := raceTestHandler(t)
	context := &StateContext{model: m}

	h.ai = true
	h.aiWPM = 250
	h.engine = typing.New([]rune("hi"))
	h.startAt = time.Now().Add(-time.Second)
	h.phase = raceTyping
	h.opponent = "AI - impossible"

	for i := 0; i < 50 && h.phase != raceDone; i++ {
		h.aiLastTick = time.Now().Add(-100 * time.Millisecond)
		h.advanceAI(context)
	}

	if h.phase != raceDone {
		t.Fatalf("phase = %v, want raceDone once the AI finished", h.phase)
	}
	if h.won {
		t.Error("the player did not win")
	}
	if h.winner != h.opponent {
		t.Errorf("winner = %q, want %q", h.winner, h.opponent)
	}
}

func TestRaceWithoutMultiplayerShowsAMessage(t *testing.T) {
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: profileTestUser()},
		styles:  testStyles(),
	}
	h := NewRaceHandler(nil, make(chan ports.RaceEvent, 1), nil, m.session.User)

	h.HandleInput(keyPress('m', "m"), &StateContext{model: m})

	if h.player != nil {
		t.Fatal("no player handle should exist without a hub")
	}
	if h.phase != raceMenu {
		t.Errorf("phase = %v, want to stay on the race menu", h.phase)
	}
	plain := dropAnsiCodes(h.Render(m))
	if !strings.Contains(plain, "multiplayer unavailable") {
		t.Errorf("missing the multiplayer message:\n%s", plain)
	}
}
