package cmd

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/ssh"
	"github.com/muesli/termenv"
)

func TestWindowSizeChangeClearsTerminal(t *testing.T) {
	m := model{width: 80, height: 24, session: &Session{}}
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	if cmd == nil {
		t.Fatal("a size change should return a clear command")
	}

	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatal("clear command should be a batch")
	}

	sawRawClear := false
	sawRendererClear := false
	for _, c := range batch {
		if c == nil {
			continue
		}
		msg := c()
		if raw, ok := msg.(tea.RawMsg); ok {
			if strings.Contains(fmt.Sprint(raw.Msg), "\x1b[2J") {
				sawRawClear = true
			}
			continue
		}
		if fmt.Sprintf("%T", msg) == "tea.clearScreenMsg" {
			sawRendererClear = true
		}
	}

	if !sawRawClear {
		t.Error("should clear the real terminal")
	}
	if !sawRendererClear {
		t.Error("should clear the renderer's model")
	}
}

func TestWindowSizeSameSizeDoesNotClear(t *testing.T) {
	m := model{width: 80, height: 24, session: &Session{}}
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if cmd != nil {
		t.Error("an unchanged size should not clear the screen")
	}
}

func TestInitAsksTerminalForSize(t *testing.T) {
	cmd := (model{}).Init()
	if cmd == nil {
		t.Fatal("Init should return a command")
	}

	msg := cmd()
	raw, ok := msg.(tea.RawMsg)
	if !ok {
		t.Fatalf("Init message = %T, want tea.RawMsg", msg)
	}
	if !strings.Contains(fmt.Sprint(raw.Msg), "\x1b[18t") {
		t.Errorf("Init should query the terminal size, got %q", raw.Msg)
	}
}

func TestTermenvProfile(t *testing.T) {
	tests := []struct {
		name string
		in   colorprofile.Profile
		want termenv.Profile
	}{
		{"true color", colorprofile.TrueColor, termenv.TrueColor},
		{"256 colors", colorprofile.ANSI256, termenv.ANSI256},
		{"16 colors", colorprofile.ANSI, termenv.ANSI},
		{"ascii", colorprofile.ASCII, termenv.Ascii},
		{"no tty", colorprofile.NoTTY, termenv.Ascii},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := termenvProfile(tt.in); got != tt.want {
				t.Errorf("termenvProfile(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestWindowSize(t *testing.T) {
	tests := []struct {
		name      string
		win       ssh.Window
		wantWidth int
		wantHght  int
	}{
		{"zero falls back to the default", ssh.Window{}, 80, 24},
		{"partial keeps the default for the missing side", ssh.Window{Width: 120}, 120, 24},
		{"client size wins", ssh.Window{Width: 120, Height: 40}, 120, 40},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			width, height := windowSize(tt.win)
			if width != tt.wantWidth || height != tt.wantHght {
				t.Errorf("windowSize(%+v) = (%d, %d), want (%d, %d)", tt.win, width, height, tt.wantWidth, tt.wantHght)
			}
		})
	}
}
