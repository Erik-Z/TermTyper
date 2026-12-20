package cmd

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"termtyper/typing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/reflow/indent"
	"github.com/muesli/reflow/wordwrap"
)

const (
	minLineLen = 5
	maxLineLen = 40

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

// InnerHeight is the area inside the app frame.
func (s Screen) InnerHeight() int { return max(s.height-2, 0) }

// tooSmall reports whether the terminal cannot show a usable screen.
func (s Screen) tooSmall() bool {
	return s.width < minScreenWidth || s.height < minScreenHeight
}

// tooSmallMessage is the honest state below the floor.
func (s Screen) tooSmallMessage() string {
	msg := fmt.Sprintf("Terminal too small (%dx%d)", s.width, s.height)
	return ansi.Truncate(msg, s.InnerWidth(), "…")
}

// Place centers content in the frame interior.
func (s Screen) Place(content string) string {
	if s.InnerWidth() <= 0 || s.InnerHeight() <= 0 {
		return ""
	}
	if s.tooSmall() {
		content = s.tooSmallMessage()
	}
	return lipgloss.Place(s.InnerWidth(), s.InnerHeight(), lipgloss.Center, lipgloss.Center, content)
}

// Pad fills the frame interior with content from the top left.
func (s Screen) Pad(content string) string {
	if s.InnerWidth() <= 0 || s.InnerHeight() <= 0 {
		return ""
	}
	if s.tooSmall() {
		content = s.tooSmallMessage()
	}
	return lipgloss.Place(s.InnerWidth(), s.InnerHeight(), lipgloss.Left, lipgloss.Top, content)
}

// RenderTest renders one test screen: the paragraph with its cursor, a header
// above it and a footer below it when one is given.
func (s Screen) RenderTest(engine *typing.Engine, header, footer string) string {
	if engine.IsZen() {
		return s.renderZen(engine, header, footer)
	}
	return s.renderStandard(engine, header, footer)
}

func (s Screen) renderStandard(engine *typing.Engine, header, footer string) string {
	termWidth, termHeight := s.InnerWidth(), s.InnerHeight()

	paragraph := renderEngineParagraph(engine, s.lineLimit(), s.styles)
	lines := strings.Split(paragraph, "\n")
	cursorLine := findCursorLine(lines, engine.Cursor())
	linesAroundCursor := strings.Join(getLinesAroundCursor(lines, cursorLine), "\n")

	indentBy := uint(math.Max(0, float64(termWidth/2-averageLineLen(lines)/2)))
	if widest := widestLineWidth(lines); int(indentBy)+widest > termWidth {
		// Wrapping can overshoot by one word; keep the indent inside the screen.
		indentBy = uint(math.Max(0, float64(termWidth-widest)))
	}

	screen := positionVertically(termHeight)
	screen += indent.String(header, indentBy) + "\n\n" + indent.String(linesAroundCursor, indentBy)

	if footer != "" {
		screen += "\n\n\n"
		screen += lipgloss.PlaceHorizontal(termWidth, lipgloss.Center, footer)
	}

	return screen
}

func (s Screen) renderZen(engine *typing.Engine, header, footer string) string {
	termHeight := s.InnerHeight()

	paragraph := renderEngineZenParagraph(engine, s.lineLimit(), s.styles)
	lines := strings.Split(paragraph, "\n")
	cursorLine := findCursorLine(lines, engine.Cursor())
	linesAroundCursor := strings.Join(getLinesAroundCursor(lines, cursorLine), "\n")

	screen := positionVertically(termHeight)
	screen += header + "\n\n" + linesAroundCursor
	if footer != "" {
		screen += "\n\n\n" + footer
	}

	return s.Place(screen)
}

// lineLimit is the paragraph width for the current terminal width.
func (s Screen) lineLimit() int {
	termWidth := s.width - 2
	reactiveLimit := (termWidth * 6) / 10
	return int(math.Min(float64(maxLineLen), math.Max(float64(minLineLen), float64(reactiveLimit))))
}

func renderEngineParagraph(engine *typing.Engine, lineLimit int, styles Styles) string {
	return renderParagraphParts(engine.Input(), engine.Target(), engine.Mistakes(), lineLimit, styles)
}

func renderEngineZenParagraph(engine *typing.Engine, lineLimit int, styles Styles) string {
	paragraph := renderInputZenMode(engine.Input(), styles)
	paragraph += renderCursorZenMode(styles)

	return wrapParagraph(paragraph, lineLimit)
}

func renderParagraphParts(input, target []rune, mistakesAt []int, lineLimit int, styles Styles) string {
	paragraph := renderInput(input, mistakesAt, target, styles)
	paragraph += renderCursor(input, target, styles)
	paragraph += renderWordsToEnter(input, target, styles)

	return wrapParagraph(paragraph, lineLimit)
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
		return style(" ", styles.cursor)
	}
	cursorLetter := target[len(input) : len(input)+1]

	return style(string(cursorLetter), styles.cursor)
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

func renderCursorZenMode(styles Styles) string {
	return style(" ", styles.cursor)
}

func renderInputZenMode(input []rune, styles Styles) string {
	var output strings.Builder
	output.WriteString(styleAll(input, styles.correct))
	return output.String()
}

func positionVertically(termHeight int) string {
	var acc strings.Builder

	for i := 0; i < termHeight/2-3; i++ {
		acc.WriteRune('\n')
	}

	return acc.String()
}

func wrapParagraph(paragraph string, lineLimit int) string {
	paragraph = strings.ReplaceAll(paragraph, " ", "💩")

	f := wordwrap.NewWriter(lineLimit)
	f.Breakpoints = []rune{'💩'}
	f.KeepNewlines = false
	f.Write([]byte(paragraph))
	f.Close()

	paragraph = strings.ReplaceAll(f.String(), "💩", " ")

	return closeLineStyles(paragraph)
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

// findCursorLine returns the wrapped line the cursor is on. Cursor positions
// are rune indexes, so line lengths are counted in runes too.
func findCursorLine(lines []string, cursorAt int) int {
	lenAcc := 0
	cursorLine := 0

	for _, line := range lines {
		lineLen := len([]rune(dropAnsiCodes(line)))

		lenAcc += lineLen

		if cursorAt <= lenAcc-1 {
			return cursorLine
		} else {
			cursorLine += 1
		}
	}

	return cursorLine
}

func getLinesAroundCursor(lines []string, cursorLine int) []string {
	cursor := cursorLine

	if cursorLine == 0 {
		cursor += 3
	} else {
		cursor += 2
	}

	low := int(math.Max(0, float64(cursorLine-1)))
	high := int(math.Min(float64(len(lines)), float64(cursor)))

	return lines[low:high]
}

func averageStringLen(strings []string) int {
	var totalLen int = 0
	var cnt int = 0

	for _, str := range strings {
		currentLen := len([]rune(dropAnsiCodes(str)))
		totalLen += currentLen
		cnt += 1
	}

	if cnt == 0 {
		cnt = 1
	}

	return totalLen / cnt
}

func averageLineLen(lines []string) int {
	return averageStringLen(lines)
}

// widestLineWidth is the widest line in cells, ANSI stripped.
func widestLineWidth(lines []string) int {
	widest := 0
	for _, line := range lines {
		if w := len([]rune(dropAnsiCodes(line))); w > widest {
			widest = w
		}
	}
	return widest
}

func dropAnsiCodes(colored string) string {
	m := regexp.MustCompile("\x1b\\[[0-9;]*m")

	return m.ReplaceAllString(colored, "")
}
