package cmd

import (
	tea "charm.land/bubbletea/v2"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.session.mu.Lock()
	defer m.session.mu.Unlock()
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		changed := (msg.Width > 0 && msg.Width != m.width) || (msg.Height > 0 && msg.Height != m.height)
		if msg.Width > 0 {
			m.width = msg.Width
		}
		if msg.Height > 0 {
			m.height = msg.Height
		}
		if changed {
			return m, clearTerminal()
		}
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		}
	}

	cmd := m.stateMachine.HandleInput(msg, &m)
	return m, cmd
}

// clearTerminal erases the real screen and the renderer's model, so the next
// frame repaints from scratch after a resize. Clearing only one of the two
// leaves stale content behind.
func clearTerminal() tea.Cmd {
	return tea.Batch(
		tea.Raw("\x1b[2J\x1b[H"),
		func() tea.Msg { return tea.ClearScreen() },
	)
}
