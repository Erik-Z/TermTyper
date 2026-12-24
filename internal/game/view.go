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

	var v tea.View
	if m.ui == nil {
		v = tea.NewView(frame(m.stateMachine.Render(&m), m.width, m.height, m.styles))
	} else {
		var base bloom.Child
		if layout, ok := m.stateMachine.CurrentHandler().(LayoutHandler); ok {
			base = layout.RenderLayout(&m)
		} else {
			base = bloom.Text(frame(m.stateMachine.Render(&m), m.width, m.height, m.styles))
		}

		panel := ""
		layer := false
		if m.palette != nil {
			panel = m.palette.panel(&m)
			layer = true
		} else if m.paletteAnim.Visible() && m.palettePanel != "" {
			panel = m.palettePanel
			layer = true
		}
		if layer {
			base = bloom.Overlay(base,
				bloom.Layer(bloom.Text(panel)).
					Modal().
					Backdrop(fx.Dim{Amount: 0.6}).
					Presence(m.paletteAnim, fx.Fade{}),
			)
		}
		v = m.ui.View(m.width, m.height, base)
	}

	v.AltScreen = true
	return v
}

func frameStyle(styles Styles) lipgloss.Style {
	border := lipgloss.NewStyle().Border(lipgloss.DoubleBorder())
	if !termenv.EnvNoColor() {
		border = border.BorderForeground(lipgloss.Color(styles.themeColor))
	}
	return border
}

func frame(content string, width, height int, styles Styles) string {
	inner := NewScreen(width, height, styles).Pad(content)
	return frameStyle(styles).Render(inner)
}

func frameLayout(content bloom.Child, width, height int, styles Styles) bloom.Child {
	return bloom.Box(frameStyle(styles), content)
}

func frameLayoutFx(content bloom.Child, styles Styles, t float64, effects ...fx.Effect) bloom.Child {
	return bloom.Box(frameStyle(styles), content).BorderFx(t, effects...)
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
