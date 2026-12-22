package race

import (
	"errors"
	"sync"
	"testing"
	"time"

	"termtyper/internal/ports"
)

// collector records the events one player receives.
type collector struct {
	mu     sync.Mutex
	events []ports.RaceEvent
}

func (c *collector) notify(e ports.RaceEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, e)
}

func (c *collector) last() ports.RaceEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.events) == 0 {
		return ports.RaceEvent{}
	}
	return c.events[len(c.events)-1]
}

func (c *collector) all() []ports.RaceEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]ports.RaceEvent(nil), c.events...)
}

func target() []rune { return []rune("hello world") }

func joinPlayer(h *Hub, name string) (ports.RaceSession, *collector, chan struct{}) {
	done := make(chan struct{})
	c := &collector{}
	return h.Join(name, target, c.notify, done), c, done
}

func TestMatchmakingPairsTwoPlayers(t *testing.T) {
	hub := NewHub()
	alice, aliceEvents, _ := joinPlayer(hub, "alice")
	bob, bobEvents, _ := joinPlayer(hub, "bob")

	code := alice.Matchmake()
	if got := bob.Matchmake(); got != code {
		t.Fatalf("bob matched into %q, want alice's room %q", got, code)
	}

	start := bobEvents.last()
	if start.Kind != ports.RaceStarted {
		t.Fatalf("bob's last event = %v, want ports.RaceStarted", start.Kind)
	}
	if start.Opponent != "alice" || string(start.Target) != "hello world" {
		t.Errorf("start event = %+v", start)
	}
	if !start.StartAt.After(time.Now()) {
		t.Error("start time should be in the future (countdown)")
	}
	if aliceEvents.last().Kind != ports.RaceStarted {
		t.Error("alice should also get the start event")
	}
}

func TestRoomsByCode(t *testing.T) {
	hub := NewHub()
	host, _, _ := joinPlayer(hub, "host")
	code := host.CreateRoom()

	joiner, joinerEvents, _ := joinPlayer(hub, "joiner")
	got, err := joiner.JoinRoom(stringToLower(code))
	if err != nil {
		t.Fatalf("JoinRoom failed: %v", err)
	}
	if got != code {
		t.Errorf("joined %q, want %q", got, code)
	}
	if joinerEvents.last().Kind != ports.RaceStarted {
		t.Error("joiner should start the race")
	}

	third, _, _ := joinPlayer(hub, "third")
	if _, err := third.JoinRoom(code); !errors.Is(err, ErrRoomFull) {
		t.Errorf("join full room error = %v, want ErrRoomFull", err)
	}

	miss, _, _ := joinPlayer(hub, "miss")
	if _, err := miss.JoinRoom("ZZZZ"); !errors.Is(err, ErrNoSuchRoom) {
		t.Errorf("join missing room error = %v, want ErrNoSuchRoom", err)
	}
}

func stringToLower(s string) string {
	out := []rune(s)
	for i := range out {
		if out[i] >= 'A' && out[i] <= 'Z' {
			out[i] += 'a' - 'A'
		}
	}
	return string(out)
}

func TestProgressAndFinish(t *testing.T) {
	hub := NewHub()
	alice, aliceEvents, _ := joinPlayer(hub, "alice")
	bob, bobEvents, _ := joinPlayer(hub, "bob")
	alice.Matchmake()
	bob.Matchmake()

	alice.Progress(5, 60)
	if got := bobEvents.last(); got.Kind != ports.RaceProgress || got.OpponentProgress != 5 || got.OpponentWPM != 60 {
		t.Errorf("bob's progress event = %+v", got)
	}

	alice.Finish(80)
	if got := aliceEvents.last(); got.Kind != ports.RaceFinished || !got.SelfWon || got.Winner != "alice" {
		t.Errorf("alice's finish event = %+v", got)
	}
	if got := bobEvents.last(); got.Kind != ports.RaceFinished || got.SelfWon || got.Winner != "alice" {
		t.Errorf("bob's finish event = %+v", got)
	}

	// Late progress from the loser is ignored.
	bob.Progress(9, 50)
	if bobEvents.last().Kind == ports.RaceProgress {
		t.Error("progress after the race ended should be ignored")
	}
}

func TestRematchNeedsBothVotes(t *testing.T) {
	hub := NewHub()
	alice, aliceEvents, _ := joinPlayer(hub, "alice")
	bob, bobEvents, _ := joinPlayer(hub, "bob")
	alice.Matchmake()
	bob.Matchmake()
	alice.Finish(80)

	alice.Rematch()
	if aliceEvents.last().Kind == ports.RaceStarted {
		t.Error("one vote should not start a rematch")
	}

	bob.Rematch()
	if aliceEvents.last().Kind != ports.RaceStarted || bobEvents.last().Kind != ports.RaceStarted {
		t.Error("both votes should start a new race")
	}
}

func TestDisconnectFreesTheRoom(t *testing.T) {
	hub := NewHub()
	alice, aliceEvents, _ := joinPlayer(hub, "alice")
	bob, _, bobDone := joinPlayer(hub, "bob")
	alice.Matchmake()
	bob.Matchmake()

	close(bobDone) // bob's session ends without calling Leave
	alice.Progress(3, 40)

	last := aliceEvents.last()
	if last.Kind != ports.RaceWaiting {
		t.Fatalf("alice's last event = %v, want ports.RaceWaiting after the opponent vanished", last.Kind)
	}
	sawLeft := false
	for _, e := range aliceEvents.all() {
		if e.Kind == ports.RaceOpponentLeft {
			sawLeft = true
		}
	}
	if !sawLeft {
		t.Error("alice should be told the opponent left")
	}
}

func TestLeaveNotifiesOpponent(t *testing.T) {
	hub := NewHub()
	alice, _, _ := joinPlayer(hub, "alice")
	bob, bobEvents, _ := joinPlayer(hub, "bob")
	alice.Matchmake()
	bob.Matchmake()

	alice.Leave()

	if bobEvents.last().Kind != ports.RaceWaiting {
		t.Errorf("bob's last event = %v, want ports.RaceWaiting", bobEvents.last().Kind)
	}
}

func TestResultsSurvivorIsNotPulledIntoANewRace(t *testing.T) {
	hub := NewHub()
	alice, aliceEvents, _ := joinPlayer(hub, "alice")
	bob, _, _ := joinPlayer(hub, "bob")
	alice.Matchmake()
	bob.Matchmake()
	alice.Finish(80)

	bob.Leave() // bob leaves the results screen

	rejoined, rejoinedEvents, _ := joinPlayer(hub, "bob")
	rejoined.Matchmake()
	if rejoinedEvents.last().Kind == ports.RaceStarted {
		t.Fatal("a rejoining opponent must not start a race while alice is on the results screen")
	}

	alice.Rematch()
	if got := aliceEvents.last(); got.Kind != ports.RaceStarted {
		t.Errorf("alice's last event = %v, want ports.RaceStarted after asking for a rematch", got.Kind)
	}
}
