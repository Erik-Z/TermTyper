package game

import (
	"unicode/utf8"

	"termtyper/internal/game/typing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// typingViewportID names the viewport that shows a typing paragraph, so the
// caret can be kept in sight from the last frame's geometry.
const typingViewportID bloom.ID = "typing"

// typingWindowRows is how many wrapped rows of the paragraph are shown at a
// time, following the caret.
const typingWindowRows = 4

// typingLayout is the bloom view state shared by the typing screens: the
// paragraph, the caret in it, and where the viewport is scrolled to. bloom
// places the terminal cursor from the wrapped layout, so no line or column
// arithmetic is needed here.
type typingLayout struct {
	buffer  *bloom.Buffer
	sel     bloom.Range
	pos     bloom.ViewportPos
	natural int // the paragraph's width before wrapping
}

// sync rebuilds the paragraph and caret from the engine, then scrolls the
// viewport to keep the caret in sight, using the last frame's geometry.
func (t *typingLayout) sync(m *model, engine *typing.Engine) {
	if engine == nil {
		return
	}
	paragraph := renderTypingParagraph(engine, m.styles)
	if t.buffer == nil {
		t.buffer = bloom.NewBuffer("")
	}
	t.buffer.SetContent(paragraph)

	plain := dropAnsiCodes(paragraph)
	t.natural = ansi.StringWidth(plain)
	at := bloom.Pos{Line: 0, Col: byteAtRune(plain, engine.Cursor())}
	t.sel = bloom.Range{Anchor: at, Head: at}

	if m.ui == nil {
		return
	}
	frame := m.ui.Frame()
	if frame == nil {
		return
	}
	view, ok := frame.Viewport(typingViewportID)
	if !ok {
		return
	}
	// One row above the caret, as the old window did, so typing down the
	// paragraph moves at the same point.
	cell, _ := view.CaretCell(t.sel)
	t.pos = view.AtRow(max(cell.Y+view.Row-1, 0))
}

// width is the viewport's width: the paragraph's natural width, plus the
// column the caret needs, capped to the line limit.
func (t *typingLayout) width(m *model) int {
	return min(NewScreen(m.width, m.height, m.styles).lineLimit(), max(t.natural+1, 1))
}

// content builds the paragraph area as a bloom layout, framed by the app's
// border and padded to the terminal size.
func (t *typingLayout) content(m *model, header, footer string) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.tooSmall() {
		return bloom.Centered(bloom.Text(screen.tooSmallMessage()))
	}

	width := t.width(m)
	left := max((screen.InnerWidth()-width)/2, 0)
	buffer := t.buffer
	if buffer == nil {
		buffer = bloom.NewBuffer("")
	}
	viewport := bloom.Viewport(buffer).
		ID(typingViewportID).
		Wrap(bloom.WrapWords).
		At(t.pos).
		Caret(&t.sel).
		Cursor(tea.NewCursor(0, 0))

	rows := []bloom.Child{
		bloom.Fixed(max(screen.InnerHeight()/2-3, 0), nil),
		bloom.Row(
			bloom.Fixed(left, nil),
			bloom.Text(header).Truncate(),
			bloom.Fill(nil),
		),
		bloom.Fixed(1, nil),
		bloom.Fixed(typingWindowRows, bloom.Row(
			bloom.Fill(nil),
			bloom.Fixed(width, viewport),
			bloom.Fill(nil),
		)),
		bloom.Fixed(2, nil),
	}
	if footer != "" {
		rows = append(rows, bloom.Centered(bloom.Text(footer)))
	}
	return bloom.Column(append(rows, bloom.Fill(nil))...)
}

// render draws the paragraph area as a string, for the non-layout path and
// tests.
func (t *typingLayout) render(m *model, header, footer string) string {
	return bloom.Render(max(m.width-2, 0), max(m.height-2, 0), t.content(m, header, footer))
}

// byteAtRune returns the byte offset of rune n in s, clamped to its length.
func byteAtRune(s string, n int) int {
	at := 0
	for range max(n, 0) {
		if at >= len(s) {
			return len(s)
		}
		_, size := utf8.DecodeRuneInString(s[at:])
		at += size
	}
	return at
}
