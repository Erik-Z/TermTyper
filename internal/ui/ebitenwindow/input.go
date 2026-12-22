package ebitenwindow

import (
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// keyMods is the modifier state when a key is handled.
type keyMods struct {
	ctrl, alt, shift bool
}

func currentMods() keyMods {
	return keyMods{
		ctrl:  ebiten.IsKeyPressed(ebiten.KeyControlLeft) || ebiten.IsKeyPressed(ebiten.KeyControlRight),
		alt:   ebiten.IsKeyPressed(ebiten.KeyAltLeft) || ebiten.IsKeyPressed(ebiten.KeyAltRight),
		shift: ebiten.IsKeyPressed(ebiten.KeyShiftLeft) || ebiten.IsKeyPressed(ebiten.KeyShiftRight),
	}
}

const (
	// repeatDelay is how long a key must be held before it repeats, in ticks.
	repeatDelay = 24
	// repeatInterval is the ticks between repeats once repeating starts.
	repeatInterval = 4
)

// repeatableKeys are the editing keys that repeat while held. Printable text
// repeats through AppendInputChars instead.
var repeatableKeys = []ebiten.Key{
	ebiten.KeyBackspace,
	ebiten.KeyDelete,
	ebiten.KeyArrowUp,
	ebiten.KeyArrowDown,
	ebiten.KeyArrowLeft,
	ebiten.KeyArrowRight,
}

// readInput returns the terminal bytes for this tick's keyboard activity:
// printable text from the OS translation plus special keys encoded the way a
// real terminal encodes them.
func readInput() []byte {
	mods := currentMods()
	var out []byte

	for _, r := range ebiten.AppendInputChars(nil) {
		if r < 0x20 || r == 0x7f {
			continue // control characters are encoded from key presses below
		}
		if (mods.ctrl && !mods.alt) || (mods.alt && !mods.ctrl) {
			continue // chords are encoded from key presses below
		}
		out = utf8.AppendRune(out, r)
	}

	for _, key := range inpututil.AppendJustPressedKeys(nil) {
		out = append(out, encodeKey(key, mods)...)
	}
	for _, key := range repeatableKeys {
		if d := inpututil.KeyPressDuration(key); d > 1 && d >= repeatDelay && (d-repeatDelay)%repeatInterval == 0 {
			out = append(out, encodeKey(key, mods)...)
		}
	}
	return out
}

// encodeKey translates one key press into the byte sequence a terminal would
// send. It returns nil for keys that carry no terminal meaning (plain letters
// are delivered by AppendInputChars instead).
func encodeKey(key ebiten.Key, mods keyMods) []byte {
	if special, ok := specialKey(key, mods); ok {
		return special
	}

	ctrl := mods.ctrl && !mods.alt
	alt := mods.alt && !mods.ctrl
	if ctrl {
		if b, ok := controlByte(key); ok {
			return []byte{b}
		}
	}
	if alt {
		if r, ok := chordRune(key, mods.shift); ok {
			return append([]byte{0x1b}, string(r)...)
		}
	}
	return nil
}

// specialKey encodes keys that are not plain text. Shift+Tab and Ctrl+Space
// are included because their meaning depends on the modifier.
func specialKey(key ebiten.Key, mods keyMods) ([]byte, bool) {
	switch key {
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		return []byte("\r"), true
	case ebiten.KeyEscape:
		return []byte{0x1b}, true
	case ebiten.KeyBackspace:
		return []byte{0x7f}, true
	case ebiten.KeyTab:
		if mods.shift {
			return []byte("\x1b[Z"), true
		}
		return []byte("\t"), true
	case ebiten.KeyArrowUp:
		return []byte("\x1b[A"), true
	case ebiten.KeyArrowDown:
		return []byte("\x1b[B"), true
	case ebiten.KeyArrowRight:
		return []byte("\x1b[C"), true
	case ebiten.KeyArrowLeft:
		return []byte("\x1b[D"), true
	case ebiten.KeyHome:
		return []byte("\x1b[H"), true
	case ebiten.KeyEnd:
		return []byte("\x1b[F"), true
	case ebiten.KeyInsert:
		return []byte("\x1b[2~"), true
	case ebiten.KeyDelete:
		return []byte("\x1b[3~"), true
	case ebiten.KeyPageUp:
		return []byte("\x1b[5~"), true
	case ebiten.KeyPageDown:
		return []byte("\x1b[6~"), true
	case ebiten.KeySpace:
		if mods.ctrl && !mods.alt {
			return []byte{0x00}, true
		}
	}
	if key >= ebiten.KeyF1 && key <= ebiten.KeyF12 {
		return []byte(functionKeys[int(key-ebiten.KeyF1)]), true
	}
	return nil, false
}

// functionKeys are the xterm sequences for F1-F12.
var functionKeys = [12]string{
	"\x1bOP", "\x1bOQ", "\x1bOR", "\x1bOS",
	"\x1b[15~", "\x1b[17~", "\x1b[18~", "\x1b[19~",
	"\x1b[20~", "\x1b[21~", "\x1b[23~", "\x1b[24~",
}

// controlByte maps a Ctrl chord to its control character.
func controlByte(key ebiten.Key) (byte, bool) {
	switch {
	case key >= ebiten.KeyA && key <= ebiten.KeyZ:
		return byte(1 + int(key-ebiten.KeyA)), true
	case key == ebiten.KeySpace:
		return 0x00, true
	case key == ebiten.KeyBracketLeft:
		return 0x1b, true
	case key == ebiten.KeyBackslash:
		return 0x1c, true
	case key == ebiten.KeyBracketRight:
		return 0x1d, true
	case key == ebiten.KeyDigit6: // Ctrl+^
		return 0x1e, true
	case key == ebiten.KeyMinus: // Ctrl+_
		return 0x1f, true
	}
	return 0, false
}

// chordRune is the character Alt is combined with: Alt+key is ESC then the
// character, the way terminals send it.
func chordRune(key ebiten.Key, shift bool) (rune, bool) {
	var r rune
	switch {
	case key >= ebiten.KeyA && key <= ebiten.KeyZ:
		r = 'a' + rune(key-ebiten.KeyA)
		if shift {
			r -= 'a' - 'A'
		}
	case key >= ebiten.KeyDigit0 && key <= ebiten.KeyDigit9:
		r = '0' + rune(key-ebiten.KeyDigit0)
	case key == ebiten.KeySpace:
		r = ' '
	default:
		return 0, false
	}
	return r, true
}
