package game

import (
	"regexp"
	"strings"
	"termtyper/internal/ports"
	"testing"

	"termtyper/internal/game/words"

	"charm.land/lipgloss/v2"
	"github.com/muesli/termenv"
)

func testStyles() Styles {
	return createStyles(termenv.ANSI256, termenv.ANSIWhite, "#FF00FF")
}

func TestFrameFillsTheScreen(t *testing.T) {
	out := frame("hello", 40, 10, testStyles())
	lines := strings.Split(out, "\n")

	if len(lines) != 10 {
		t.Fatalf("frame height = %d lines, want 10", len(lines))
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != 40 {
			t.Errorf("line %d width = %d, want 40", i, w)
		}
	}

	plain := dropAnsiCodes(out)
	if !strings.Contains(plain, "hello") {
		t.Error("frame lost the content")
	}
	if !strings.Contains(plain, "╔") || !strings.Contains(plain, "╝") {
		t.Error("expected a double border")
	}
}

func TestMistakeStyleIsNotColorOnly(t *testing.T) {
	seq := testStyles().mistake("x").String()
	if !regexp.MustCompile(`\x1b\[[0-9;]*4[0-9;]*m`).MatchString(seq) {
		t.Errorf("mistake style should underline as well as color: %q", seq)
	}
}

func TestFrameHonorsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	out := frame("x", 20, 6, testStyles())
	if strings.Contains(out, "255;0;255") {
		t.Error("border should not be colored when NO_COLOR is set")
	}
}

func TestPlaceShowsTooSmallState(t *testing.T) {
	out := dropAnsiCodes(NewScreen(80, 5, testStyles()).Place("content"))

	if strings.Contains(out, "content") {
		t.Error("content should be replaced by the too-small state")
	}
	if !strings.Contains(out, "Terminal too small") {
		t.Errorf("output = %q, want the too-small message", out)
	}
}

func TestPlaceTruncatesTooSmallMessage(t *testing.T) {
	out := NewScreen(10, 4, testStyles()).Place("content")
	lines := strings.Split(out, "\n")

	if len(lines) != 2 {
		t.Errorf("lines = %d, want the 2 inner rows", len(lines))
	}
	for i, line := range lines {
		if w := len([]rune(line)); w > 8 {
			t.Errorf("line %d width = %d, want <= 8: %q", i, w, line)
		}
	}
}

func TestPlaceFillsInnerArea(t *testing.T) {
	out := NewScreen(40, 12, testStyles()).Place("content")
	lines := strings.Split(out, "\n")

	if len(lines) != 10 {
		t.Fatalf("lines = %d, want 10", len(lines))
	}
	for i, line := range lines {
		if w := len([]rune(line)); w != 38 {
			t.Errorf("line %d width = %d, want 38", i, w)
		}
	}
}

func TestLineLimit(t *testing.T) {
	tests := []struct {
		name  string
		width int
		want  int
	}{
		{"narrow terminal clamps to the minimum", 10, minLineLen},
		{"mid terminal uses 60% of the width", 52, 30},
		{"wide terminal uses the maximum", 200, maxLineLen},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewScreen(tt.width, 24, testStyles()).lineLimit()
			if got != tt.want {
				t.Errorf("lineLimit = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestEveryScreenAvoidsBackgroundStyledSpaces(t *testing.T) {
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: NewGuestUser()},
		styles:  testStyles(),
	}
	menu := MainMenuHandler{
		currentUser:            m.session.User,
		timerTestWordGenerator: words.NewGenerator(),
	}

	h := NewTimerTestHandler(menu)
	for _, r := range "hello there" {
		h.engine.Apply(r, 0)
	}

	// huh's text input cursor is a reverse block baked into bubbles, so forms
	// are out of scope here; these are the screens the app fully owns.
	views := []string{
		NewPreAuthHandler().Render(m),
		NewMainMenuHandler(m.session.User, m).Render(m),
		h.Render(m),
		NewZenModeHandler(menu).Render(m),
	}

	// The white-bar bug came from a background-producing pen (reverse or a
	// background color) sitting on the last cell of a line. Interior cursor
	// spaces are fine.
	sgr := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, view := range views {
		for _, line := range strings.Split(view, "\n") {
			matches := sgr.FindAllStringIndex(line, -1)
			for i, match := range matches {
				_ = i
				seq := line[match[0]:match[1]]
				if !hasBackgroundParam(seq) {
					continue
				}
				tail := sgr.ReplaceAllString(line[match[1]:], "")
				if strings.HasPrefix(tail, " ") && strings.TrimSpace(tail) == "" {
					t.Errorf("line ends with a background-styled space: %q in line %q", seq, dropAnsiCodes(line))
				}
			}
		}
	}
}

func hasBackgroundParam(seq string) bool {
	params := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
	for _, p := range strings.Split(params, ";") {
		if p == "7" || p == "47" || p == "107" {
			return true
		}
	}
	return false
}
