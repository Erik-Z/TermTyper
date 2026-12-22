package game

import (
	tea "charm.land/bubbletea/v2"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.session.Lock()
	defer m.session.Unlock()
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		width, height := msg.Width, msg.Height
		if width <= 0 {
			width = m.width
			if width <= 0 {
				width = 80
			}
		}
		if height <= 0 {
			height = m.height
			if height <= 0 {
				height = 24
			}
		}

		m.width, m.height = width, height

		if width != msg.Width || height != msg.Height {
			return m, func() tea.Msg {
				return tea.WindowSizeMsg{Width: width, Height: height}
			}
		}
		return m, nil
	case BackendTickMsg:
		if m.backendTick != nil {
			return m, m.backendTick()
		}
		return m, nil
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		}
	}

	if m.palette != nil {
		closed, cmd := m.palette.HandleInput(msg, &StateContext{model: &m})
		if closed {
			m.palette = nil
		}
		return m, cmd
	}
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == ";" && paletteAllowed(m.stateMachine.GetCurrentState()) {
		m.palette = NewPaletteHandler(m.session.User.Config)
		return m, m.palette.Init()
	}

	cmd := m.stateMachine.HandleInput(msg, &m)
	return m, cmd
}
