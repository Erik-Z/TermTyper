package cmd

import (
	"strings"
	"testing"

	"termtyper/typing"

	"github.com/muesli/termenv"
)

func testStyles() Styles {
	return createStyles(termenv.ANSI256, termenv.ANSIWhite, "#FF00FF")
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

func TestWrapParagraphUsesTheGivenLimit(t *testing.T) {
	paragraph := strings.Repeat("word ", 30)
	narrow := wrapParagraph(paragraph, 16)
	wide := wrapParagraph(paragraph, 40)

	if strings.Count(narrow, "\n") <= strings.Count(wide, "\n") {
		t.Error("a narrower limit should wrap into more lines")
	}
}
