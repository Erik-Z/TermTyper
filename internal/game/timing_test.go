package game

import (
	"termtyper/internal/game/typing"
	"testing"
	"time"
)

func TestStopWatchElapsedAccuracy(t *testing.T) {
	tests := []struct {
		name         string
		waitDuration time.Duration
		tolerance    time.Duration
	}{
		{
			name:         "1 second wait",
			waitDuration: time.Second,
			tolerance:    100 * time.Millisecond,
		},
		{
			name:         "500 milliseconds wait",
			waitDuration: 500 * time.Millisecond,
			tolerance:    100 * time.Millisecond,
		},
		{
			name:         "2 seconds wait",
			waitDuration: 2 * time.Second,
			tolerance:    150 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sw := &StopWatch{
				isRunning: false,
			}

			sw.startTime = time.Now()
			sw.isRunning = true

			time.Sleep(tt.waitDuration)

			elapsed := sw.Elapsed()

			diff := elapsed - tt.waitDuration
			if diff < 0 {
				diff = -diff
			}

			if diff > tt.tolerance {
				t.Errorf("elapsed time %v differs from expected %v by more than tolerance %v (diff: %v)",
					elapsed, tt.waitDuration, tt.tolerance, diff)
			}
		})
	}
}

func TestStopWatchElapsedNotRunning(t *testing.T) {
	sw := &StopWatch{
		isRunning: false,
		startTime: time.Now(),
	}

	elapsed := sw.Elapsed()
	if elapsed != 0 {
		t.Errorf("expected 0 when not running, got %v", elapsed)
	}
}

func TestTimerElapsedAccuracy(t *testing.T) {
	tests := []struct {
		name         string
		waitDuration time.Duration
		tolerance    time.Duration
	}{
		{
			name:         "1 second wait",
			waitDuration: time.Second,
			tolerance:    100 * time.Millisecond,
		},
		{
			name:         "500 milliseconds wait",
			waitDuration: 500 * time.Millisecond,
			tolerance:    100 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tm := &Timer{
				isRunning: false,
			}

			tm.startTime = time.Now()
			tm.isRunning = true

			time.Sleep(tt.waitDuration)

			elapsed := tm.Elapsed()

			diff := elapsed - tt.waitDuration
			if diff < 0 {
				diff = -diff
			}

			if diff > tt.tolerance {
				t.Errorf("elapsed time %v differs from expected %v by more than tolerance %v (diff: %v)",
					elapsed, tt.waitDuration, tt.tolerance, diff)
			}
		})
	}
}

func TestTimerElapsedNotRunning(t *testing.T) {
	tm := &Timer{
		isRunning: false,
		startTime: time.Now(),
	}

	elapsed := tm.Elapsed()
	if elapsed != 0 {
		t.Errorf("expected 0 when not running, got %v", elapsed)
	}
}

func TestTimerElapsedTimedOut(t *testing.T) {
	duration := 30 * time.Second
	tm := &Timer{
		isRunning: true,
		timedout:  true,
		duration:  duration,
	}

	elapsed := tm.Elapsed()
	if elapsed != duration {
		t.Errorf("expected %v when timed out, got %v", duration, elapsed)
	}
}

func TestReplayKeyPressTiming(t *testing.T) {
	record := []typing.KeyPress{
		{Key: 'h', Timestamp: 0},
		{Key: 'e', Timestamp: 100},
		{Key: 'l', Timestamp: 200},
		{Key: 'l', Timestamp: 300},
		{Key: 'o', Timestamp: 400},
	}

	handler := NewReplayHandler([]rune("hello"), record, MainMenuHandler{}, "timer", nil)

	// Pretend the replay clock has already run past every recorded key.
	handler.stopwatch.startTime = time.Now().Add(-500 * time.Millisecond)
	handler.stopwatch.isRunning = true
	handler.isReplayInProcess = true

	for range record {
		handler.HandleInput(nil, &StateContext{})
	}

	if got := string(handler.engine.Input()); got != "hello" {
		t.Errorf("replayed input = %q, want %q", got, "hello")
	}
	if !handler.replayDone {
		t.Error("replayDone = false, want true")
	}
}
