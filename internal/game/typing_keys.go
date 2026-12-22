package game

import (
	"time"

	"termtyper/internal/game/typing"

	tea "charm.land/bubbletea/v2"
)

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

func isTextKey(msg tea.KeyPressMsg) bool {
	return len(msg.Text) > 0 || msg.String() == "space"
}
