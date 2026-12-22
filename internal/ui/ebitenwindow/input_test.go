package ebitenwindow

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestEncodeKey(t *testing.T) {
	tests := []struct {
		name string
		key  ebiten.Key
		mods keyMods
		want string
	}{
		{name: "enter", key: ebiten.KeyEnter, want: "\r"},
		{name: "numpad enter", key: ebiten.KeyNumpadEnter, want: "\r"},
		{name: "escape", key: ebiten.KeyEscape, want: "\x1b"},
		{name: "backspace", key: ebiten.KeyBackspace, want: "\x7f"},
		{name: "tab", key: ebiten.KeyTab, want: "\t"},
		{name: "shift tab", key: ebiten.KeyTab, mods: keyMods{shift: true}, want: "\x1b[Z"},
		{name: "arrow up", key: ebiten.KeyArrowUp, want: "\x1b[A"},
		{name: "arrow down", key: ebiten.KeyArrowDown, want: "\x1b[B"},
		{name: "arrow right", key: ebiten.KeyArrowRight, want: "\x1b[C"},
		{name: "arrow left", key: ebiten.KeyArrowLeft, want: "\x1b[D"},
		{name: "home", key: ebiten.KeyHome, want: "\x1b[H"},
		{name: "end", key: ebiten.KeyEnd, want: "\x1b[F"},
		{name: "insert", key: ebiten.KeyInsert, want: "\x1b[2~"},
		{name: "delete", key: ebiten.KeyDelete, want: "\x1b[3~"},
		{name: "page up", key: ebiten.KeyPageUp, want: "\x1b[5~"},
		{name: "page down", key: ebiten.KeyPageDown, want: "\x1b[6~"},
		{name: "f1", key: ebiten.KeyF1, want: "\x1bOP"},
		{name: "f5", key: ebiten.KeyF5, want: "\x1b[15~"},
		{name: "f12", key: ebiten.KeyF12, want: "\x1b[24~"},
		{name: "ctrl+c", key: ebiten.KeyC, mods: keyMods{ctrl: true}, want: "\x03"},
		{name: "ctrl+a", key: ebiten.KeyA, mods: keyMods{ctrl: true}, want: "\x01"},
		{name: "ctrl+space", key: ebiten.KeySpace, mods: keyMods{ctrl: true}, want: "\x00"},
		{name: "ctrl+bracket", key: ebiten.KeyBracketLeft, mods: keyMods{ctrl: true}, want: "\x1b"},
		{name: "alt+x", key: ebiten.KeyX, mods: keyMods{alt: true}, want: "\x1bx"},
		{name: "alt+shift+x", key: ebiten.KeyX, mods: keyMods{alt: true, shift: true}, want: "\x1bX"},
		{name: "alt+digit", key: ebiten.KeyDigit5, mods: keyMods{alt: true}, want: "\x1b5"},
		{name: "altgr is text, not a chord", key: ebiten.KeyE, mods: keyMods{ctrl: true, alt: true}, want: ""},
		{name: "plain letter is text", key: ebiten.KeyQ, want: ""},
		{name: "plain digit is text", key: ebiten.KeyDigit1, want: ""},
		{name: "unhandled key", key: ebiten.KeyCapsLock, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(encodeKey(tt.key, tt.mods)); got != tt.want {
				t.Errorf("encodeKey(%v): got %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestANSI256Palette(t *testing.T) {
	tests := []struct {
		index uint32
		want  [3]uint8
	}{
		{0, [3]uint8{0x00, 0x00, 0x00}},
		{9, [3]uint8{0xff, 0x00, 0x00}},
		{16, [3]uint8{0x00, 0x00, 0x00}},
		{196, [3]uint8{0xff, 0x00, 0x00}},
		{231, [3]uint8{0xff, 0xff, 0xff}},
		{232, [3]uint8{8, 8, 8}},
		{255, [3]uint8{238, 238, 238}},
	}
	for _, tt := range tests {
		c := ansi256(tt.index)
		got := [3]uint8{c.R, c.G, c.B}
		if got != tt.want {
			t.Errorf("ansi256(%d): got %v, want %v", tt.index, got, tt.want)
		}
	}
}
