package cmd

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/muesli/termenv"
)

var resultsStyle = lipgloss.NewStyle().
	Align(lipgloss.Center).
	PaddingTop(1).
	PaddingBottom(1).
	PaddingLeft(5).
	PaddingRight(5)

func (m model) View() tea.View {
	m.session.mu.Lock()
	defer m.session.mu.Unlock()

	content := m.stateMachine.Render(&m)
	if m.palette != nil {
		content = m.palette.Overlay(content, &m)
	}

	v := tea.NewView(frame(content, m.width, m.height, m.styles))
	v.AltScreen = true
	return v
}

// frame fits content to the screen and draws the app border around it in the
// current theme color.
func frame(content string, width, height int, styles Styles) string {
	inner := NewScreen(width, height, styles).Pad(content)

	border := lipgloss.NewStyle().Border(lipgloss.DoubleBorder())
	if !termenv.EnvNoColor() {
		border = border.BorderForeground(lipgloss.Color(styles.themeColor))
	}

	return border.Render(inner)
}

func wrapWithCursor(shouldWrap bool, line string, stringStyle StringStyle) string {
	cursor := " "
	cursorClose := " "
	if shouldWrap {
		cursor = style(">", stringStyle)
		cursorClose = style("<", stringStyle)
	}
	return fmt.Sprintf("%s %s %s", cursor, line, cursorClose)
}

func style(str string, style StringStyle) string {
	return style(str).String()
}

func styleAll(runes []rune, style StringStyle) string {
	var acc strings.Builder

	for idx, char := range runes {
		_ = idx
		acc.WriteString(style(string(char)).String())
	}

	return acc.String()
}
