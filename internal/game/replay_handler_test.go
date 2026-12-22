package game

import (
	"termtyper/internal/ports"
	"testing"
	"time"

	"termtyper/internal/game/typing"

	tea "charm.land/bubbletea/v2"
)

func TestReplayCatchesUpOnDueKeys(t *testing.T) {
	record := []typing.KeyPress{
		{Key: 'h', Timestamp: 0},
		{Key: 'e', Timestamp: 100},
		{Key: 'l', Timestamp: 200},
	}
	h := NewReplayHandler([]rune("hello"), record, MainMenuHandler{}, "timer", nil)
	h.stopwatch.startTime = time.Now().Add(-time.Second)
	h.stopwatch.isRunning = true
	h.isReplayInProcess = true

	h.HandleInput(nil, &StateContext{})

	if got := string(h.engine.Input()); got != "hel" {
		t.Errorf("input = %q, want %q: every due key should land in one step", got, "hel")
	}
	if !h.replayDone {
		t.Error("replay should be done once the record is consumed")
	}
}

func TestReplayEscExitsMidReplay(t *testing.T) {
	back := &ResultsHandler{BaseStateHandler: NewBaseStateHandler(StateResults)}
	h := NewReplayHandler([]rune("hello"), []typing.KeyPress{{Key: 'h'}}, MainMenuHandler{}, "timer", back)
	h.isReplayInProcess = true

	m := &model{session: &ports.Session{User: NewGuestUser()}}
	next, _ := h.HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next != back {
		t.Errorf("esc returned %T (state %d), want the previous results page", next, next.GetStateType())
	}
}

func TestResultsReplayReturnsToResults(t *testing.T) {
	m := &model{session: &ports.Session{User: NewGuestUser()}, styles: testStyles()}
	results := &ResultsHandler{
		BaseStateHandler: NewBaseStateHandler(StateResults),
		resultsSelection: []string{"Next Test", "Main Menu", "Replay"},
		cursor:           2,
	}

	next, _ := results.HandleInput(keyPress(tea.KeyEnter, ""), &StateContext{model: m})
	replay, ok := next.(*ReplayHandler)
	if !ok {
		t.Fatalf("enter on Replay returned %T", next)
	}

	back, _ := replay.HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})
	if back != results {
		t.Errorf("esc from replay returned %T, want the original results handler", back)
	}
}
