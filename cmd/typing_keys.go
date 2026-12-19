package cmd

import (
	"time"

	"termtyper/typing"

	tea "charm.land/bubbletea/v2"
)

// handleTypingKey feeds a typing key to the engine and reports what happened.
// handled is false for keys the engine does not consume, so handlers can keep
// their navigation keys.
func handleTypingKey(engine *typing.Engine, msg tea.KeyPressMsg, at time.Duration) (typing.InputResult, bool) {
	switch msg.String() {
	case "backspace":
		engine.Backspace(at)
		return typing.InputResult{}, true
	case "ctrl+backspace", "ctrl+t":
		engine.CtrlBackspace(at)
		return typing.InputResult{}, true
	}

	text := []rune(msg.Text)
	if len(text) == 0 && msg.String() == "space" {
		text = []rune{' '}
	}
	if len(text) != 1 {
		return typing.InputResult{}, false
	}

	return engine.Apply(text[0], at), true
}

// isTextKey reports whether msg is typing input (a printable rune or space).
func isTextKey(msg tea.KeyPressMsg) bool {
	return len(msg.Text) > 0 || msg.String() == "space"
}
