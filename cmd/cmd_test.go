package cmd

import (
	"fmt"
	"strings"
	"testing"

	"termtyper/database"
	"termtyper/words"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"github.com/charmbracelet/colorprofile"
	"github.com/muesli/termenv"
)

func TestWindowSizeZeroKeepsTheLastSize(t *testing.T) {
	m := model{width: 80, height: 24, session: &Session{}}

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 0, Height: 0})
	if cmd == nil {
		t.Fatal("a degenerate size should be corrected")
	}

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			if c != nil {
				msg = c()
				break
			}
		}
	}

	size, ok := msg.(tea.WindowSizeMsg)
	if !ok {
		t.Fatalf("correction = %T, want tea.WindowSizeMsg", msg)
	}
	if size.Width != 80 || size.Height != 24 {
		t.Errorf("corrected size = %dx%d, want 80x24", size.Width, size.Height)
	}
}

func TestWindowSizeAppliesValidSize(t *testing.T) {
	m := model{width: 80, height: 24, session: &Session{}}

	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	got := next.(model)

	if got.width != 120 || got.height != 30 {
		t.Errorf("size = %dx%d, want 120x30", got.width, got.height)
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

func TestResolveColorProfile(t *testing.T) {
	tests := []struct {
		name     string
		detected termenv.Profile
		env      []string
		want     termenv.Profile
	}{
		{"detected wins", termenv.ANSI256, []string{"TERM=dumb"}, termenv.ANSI256},
		{"falls back to TERM", termenv.Ascii, []string{"TERM=xterm-256color"}, termenv.ANSI256},
		{"falls back to COLORTERM", termenv.Ascii, []string{"TERM=xterm", "COLORTERM=truecolor"}, termenv.TrueColor},
		{"dumb stays ascii", termenv.Ascii, []string{"TERM=dumb"}, termenv.Ascii},
		{"honors NO_COLOR", termenv.Ascii, []string{"TERM=xterm-256color", "NO_COLOR=1"}, termenv.Ascii},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveColorProfile(tt.detected, tt.env); got != tt.want {
				t.Errorf("resolveColorProfile(%v, %v) = %v, want %v", tt.detected, tt.env, got, tt.want)
			}
		})
	}
}

func TestRunningTestsShowControlsHint(t *testing.T) {
	menu := MainMenuHandler{
		currentUser: &database.ApplicationUser{
			Id:     0,
			Config: &database.UserConfig{Time: 30, Words: 30},
		},
		timerTestWordGenerator: words.NewGenerator(),
		wordTestWordGenerator:  words.NewGenerator(),
	}
	m := &model{
		width:   80,
		height:  24,
		session: &Session{User: newGuestUser()},
		styles:  testStyles(),
	}

	timerHandler := NewTimerTestHandler(menu)
	timerHandler.timer.isRunning = true
	if plain := dropAnsiCodes(timerHandler.Render(m)); !strings.Contains(plain, "esc to menu") {
		t.Error("timer should keep the controls hint while running")
	}

	zenHandler := NewZenModeHandler(menu)
	zenHandler.stopwatch.isRunning = true
	if plain := dropAnsiCodes(zenHandler.Render(m)); !strings.Contains(plain, "esc to menu") {
		t.Error("zen should keep the controls hint while running")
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
