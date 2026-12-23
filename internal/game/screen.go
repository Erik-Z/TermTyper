package game

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"termtyper/internal/game/typing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	minLineLen = 5
	maxLineLen = 100

	// Below this the app cannot show anything usable, so it says so.
	minScreenWidth  = 20
	minScreenHeight = 8
)

// Screen renders the app for one terminal size and style set.
type Screen struct {
	width  int
	height int
	styles Styles
}

func NewScreen(width, height int, styles Styles) Screen {
	return Screen{width: width, height: height, styles: styles}
}

// InnerWidth is the area inside the app frame.
func (s Screen) InnerWidth() int { return max(s.width-2, 0) }

func (s Screen) InnerHeight() int { return max(s.height-2, 0) }

func (s Screen) tooSmall() bool {
	return s.width < minScreenWidth || s.height < minScreenHeight
}

func (s Screen) tooSmallMessage() string {
	msg := fmt.Sprintf("Terminal too small (%dx%d)", s.width, s.height)
	return ansi.Truncate(msg, s.InnerWidth(), "…")
}

func (s Screen) Place(content string) string {
	if s.InnerWidth() <= 0 || s.InnerHeight() <= 0 {
		return ""
	}
	if s.tooSmall() {
		content = s.tooSmallMessage()
	}
	return lipgloss.Place(s.InnerWidth(), s.InnerHeight(), lipgloss.Center, lipgloss.Center, content)
}

func (s Screen) Pad(content string) string {
	if s.InnerWidth() <= 0 || s.InnerHeight() <= 0 {
		return ""
	}
	if s.tooSmall() {
		content = s.tooSmallMessage()
	}
	return lipgloss.Place(s.InnerWidth(), s.InnerHeight(), lipgloss.Left, lipgloss.Top, content)
}

func renderTypingParagraph(engine *typing.Engine, styles Styles) string {
	var paragraph string
	if engine.IsZen() {
		paragraph = renderInputZenMode(engine.Input(), styles) + renderCursorZenMode()
	} else {
		paragraph = renderInput(engine.Input(), engine.Mistakes(), engine.Target(), styles)
		paragraph += renderCursor(engine.Input(), engine.Target(), styles)
		paragraph += renderWordsToEnter(engine.Input(), engine.Target(), styles)
	}
	return closeLineStyles(paragraph)
}

func (s Screen) lineLimit() int {
	reactiveLimit := (s.InnerWidth() * 6) / 10
	return int(math.Min(float64(maxLineLen), math.Max(float64(minLineLen), float64(reactiveLimit))))
}

func renderInput(input []rune, mistakesAt []int, target []rune, styles Styles) string {
	mistakes := append([]int(nil), mistakesAt...)
	sort.Ints(mistakes)

	var output strings.Builder

	if len(mistakes) == 0 {
		output.WriteString(styleAll(input, styles.correct))
	} else {
		previousMistake := -1

		for _, mistakeAt := range mistakes {
			sliceUntilMistake := input[previousMistake+1 : mistakeAt]

			mistakeSlice := target[mistakeAt : mistakeAt+1]
			if string(mistakeSlice) == " " {
				mistakeSlice = input[mistakeAt : mistakeAt+1]
			}

			output.WriteString(styleAll(sliceUntilMistake, styles.correct))
			output.WriteString(style(string(mistakeSlice), styles.mistake))

			previousMistake = mistakeAt
		}

		inputAfterLastMistake := input[previousMistake+1:]
		output.WriteString(styleAll(inputAfterLastMistake, styles.correct))
	}

	return output.String()
}

func renderCursor(input, target []rune, styles Styles) string {
	if len(input) == len(target) {
		return " "
	}
	// The cursor cell is still untyped text: keep the untyped style so it
	// doesn't read as a typed letter when the terminal cursor blinks off.
	return style(string(target[len(input)]), styles.toEnter)
}

func renderWordsToEnter(input, target []rune, styles Styles) string {
	if len(input) == len(target) {
		return ""
	}
	wordsToEnter := target[len(input)+1:]

	// Style each rune on its own so the run never stays open across a wrapped
	// line: trailing padding must not inherit the style.
	return styleAll(wordsToEnter, styles.toEnter)
}

func renderCursorZenMode() string {
	return " "
}

func renderInputZenMode(input []rune, styles Styles) string {
	var output strings.Builder
	output.WriteString(styleAll(input, styles.correct))
	return output.String()
}

var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;]*m")

// closeLineStyles appends a reset to every line that ends inside an SGR style,
// so padding added after the line cannot inherit that style.
func closeLineStyles(paragraph string) string {
	lines := strings.Split(paragraph, "\n")
	for i, line := range lines {
		matches := sgrPattern.FindAllString(line, -1)
		if len(matches) == 0 {
			continue
		}
		if last := matches[len(matches)-1]; last != "\x1b[0m" && last != "\x1b[m" {
			lines[i] = line + "\x1b[0m"
		}
	}
	return strings.Join(lines, "\n")
}

func dropAnsiCodes(colored string) string {
	return sgrPattern.ReplaceAllString(colored, "")
}
