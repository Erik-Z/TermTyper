package cmd

import (
	"regexp"
	"strings"
	"testing"

	"termtyper/typing"
	"termtyper/words"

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
		{"wide terminal clamps to the maximum", 200, maxLineLen},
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

func TestFindCursorLineCountsRunes(t *testing.T) {
	lines := []string{"héllo", "wörld"}

	if got := findCursorLine(lines, 5); got != 1 {
		t.Errorf("cursor at 5 = line %d, want 1 (byte counting would say 0)", got)
	}
	if got := findCursorLine(lines, 0); got != 0 {
		t.Errorf("cursor at 0 = line %d, want 0", got)
	}
}

func TestAverageLineLenUsesEveryLine(t *testing.T) {
	if got := averageLineLen([]string{"hi", "hello", "world"}); got != 4 {
		t.Errorf("averageLineLen = %d, want 4 (last line must not be dropped)", got)
	}
}

func TestRenderTestStandard(t *testing.T) {
	engine := typing.New([]rune("hello world"))
	engine.Apply('h', 0)
	engine.Apply('e', 0)

	out := NewScreen(80, 24, testStyles()).RenderTest(engine, "HEADER", "FOOTER")
	plain := dropAnsiCodes(out)

	for _, want := range []string{"HEADER", "FOOTER", "hello world"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
}

func TestRenderTestWithoutFooter(t *testing.T) {
	engine := typing.New([]rune("hello"))
	out := NewScreen(80, 24, testStyles()).RenderTest(engine, "HEADER", "")
	plain := dropAnsiCodes(out)

	if !strings.Contains(plain, "HEADER") {
		t.Errorf("output missing header:\n%s", plain)
	}
	if strings.Contains(plain, "FOOTER") {
		t.Error("unexpected footer")
	}
}

func TestRenderTestZen(t *testing.T) {
	engine := typing.NewZen()
	engine.Apply('a', 0)
	engine.Apply('b', 0)

	out := NewScreen(80, 24, testStyles()).RenderTest(engine, "ZEN", "")
	plain := dropAnsiCodes(out)

	if !strings.Contains(plain, "ZEN") || !strings.Contains(plain, "ab") {
		t.Errorf("zen output missing content:\n%s", plain)
	}
}

func TestEveryScreenAvoidsBackgroundEscapes(t *testing.T) {
	m := &model{
		width:   80,
		height:  24,
		session: &Session{User: newGuestUser()},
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
		NewSettingsHandler(m.session.User).Render(m),
	}

	bgSequence := regexp.MustCompile("\x1b\\[[0-9;]*m")
	for _, view := range views {
		for _, seq := range bgSequence.FindAllString(view, -1) {
			params := strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m")
			for _, p := range strings.Split(params, ";") {
				if p == "7" || p == "47" || p == "107" {
					t.Errorf("view contains a background-producing SGR %q", seq)
				}
			}
		}
	}
}

func TestRenderTestLinesCloseStyles(t *testing.T) {
	engine := typing.New([]rune(strings.Repeat("word ", 30)))
	engine.Apply('w', 0)

	out := NewScreen(80, 24, testStyles()).RenderTest(engine, "", "")
	for i, line := range strings.Split(out, "\n") {
		matches := sgrPattern.FindAllString(line, -1)
		if len(matches) == 0 {
			continue
		}
		if last := matches[len(matches)-1]; last != "\x1b[0m" && last != "\x1b[m" {
			t.Errorf("line %d ends inside style %q: %q", i, last, dropAnsiCodes(line))
		}
	}
}

func TestWrapParagraphUsesTheGivenLimit(t *testing.T) {
	paragraph := strings.Repeat("word ", 30)
	narrow := wrapParagraph(paragraph, 16)
	wide := wrapParagraph(paragraph, 40)

	if strings.Count(narrow, "\n") <= strings.Count(wide, "\n") {
		t.Error("a narrower limit should wrap into more lines")
	}
}
