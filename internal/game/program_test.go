package game

import (
	"bytes"
	"strings"
	"termtyper/internal/ports"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// TestProgramRunsAndQuits is a smoke test for the event loop: the upgraded
// bubbletea must still run our model, render it and quit on ctrl+c.
func TestProgramRunsAndQuits(t *testing.T) {
	m := model{
		width:        80,
		height:       24,
		session:      &ports.Session{User: NewGuestUser()},
		styles:       testStyles(),
		stateMachine: NewStateMachine(),
	}

	var out bytes.Buffer
	p := tea.NewProgram(&m,
		tea.WithInput(strings.NewReader("\x03")),
		tea.WithOutput(&out),
		tea.WithWindowSize(80, 24),
	)

	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("program failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit on ctrl+c")
	}

	if !strings.Contains(dropAnsiCodes(out.String()), "a terminal typing test") {
		t.Errorf("program did not render the pre-auth screen: %q", dropAnsiCodes(out.String()))
	}
}
