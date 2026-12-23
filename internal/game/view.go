package game

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/fx"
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
	m.session.Lock()
	defer m.session.Unlock()

	m.cursor = nil
	framed := frame(m.stateMachine.Render(&m), m.width, m.height, m.styles)

	var v tea.View
	if m.ui == nil {
		v = tea.NewView(framed)
	} else {
		panel := ""
		layer := false
		if m.palette != nil {
			m.cursor = nil
			panel = m.palette.panel(&m)
			layer = true
		} else if m.paletteAnim.Visible() && m.palettePanel != "" {
			// The palette is fading out: draw its last frame until it's gone.
			panel = m.palettePanel
			layer = true
		}
		tree := bloom.Child(bloom.Text(framed))
		if layer {
			tree = bloom.Overlay(bloom.Text(framed),
				bloom.Layer(bloom.Text(panel)).
					Modal().
					Backdrop(fx.Dim{Amount: 0.6}).
					Presence(m.paletteAnim, fx.Fade{}),
			)
		}
		v = m.ui.View(m.width, m.height, tree)
	}

	if m.cursor != nil {
		// The frame adds one cell around the screen.
		v.Cursor = tea.NewCursor(m.cursor.X+1, m.cursor.Y+1)
	}
	v.AltScreen = true
	return v
}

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
