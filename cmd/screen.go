package cmd

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"termtyper/typing"

	tea "charm.land/bubbletea/v2"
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

func (s Screen) RenderTest(engine *typing.Engine, header, footer string) (string, *tea.Cursor) {
	if s.tooSmall() {
		return s.Place(""), nil
	}
	if engine.IsZen() {
		return s.renderZen(engine, header, footer)
	}
	return s.renderStandard(engine, header, footer)
}

func (s Screen) renderStandard(engine *typing.Engine, header, footer string) (string, *tea.Cursor) {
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

	line, column := wrappedOffset(lines, engine.Cursor())
	top := max(termHeight/2-3, 0)
	cursor := tea.NewCursor(int(indentBy)+column, top+2+line-max(cursorLine-1, 0))

	return screen, cursor
}

func (s Screen) renderZen(engine *typing.Engine, header, footer string) (string, *tea.Cursor) {
	paragraph := renderEngineZenParagraph(engine, s.lineLimit(), s.styles)
	lines := strings.Split(paragraph, "\n")
	cursorLine := findCursorLine(lines, engine.Cursor())
	linesAroundCursor := getLinesAroundCursor(lines, cursorLine)
	low := max(cursorLine-1, 0)

	paragraphWidth := widestLineWidth(lines)
	blockWidth := max(paragraphWidth, max(lipgloss.Width(header), lipgloss.Width(footer)))
	paragraphLeft := max((blockWidth-paragraphWidth)/2, 0)

	block := []string{lipgloss.PlaceHorizontal(blockWidth, lipgloss.Center, header), ""}
	for _, line := range linesAroundCursor {
		block = append(block, strings.Repeat(" ", paragraphLeft)+line)
	}
	if footer != "" {
		block = append(block, "", lipgloss.PlaceHorizontal(blockWidth, lipgloss.Center, footer))
	}

	offsetX := max((s.InnerWidth()-blockWidth)/2, 0)
	offsetY := max((s.InnerHeight()-len(block))/2, 0)

	line, column := wrappedOffset(lines, engine.Cursor())
	cursor := tea.NewCursor(offsetX+paragraphLeft+column, offsetY+2+line-low)

	// Place would center every line again, so position the block explicitly.
	rows := make([]string, 0, offsetY+len(block))
	for i := 0; i < offsetY; i++ {
		rows = append(rows, "")
	}
	left := strings.Repeat(" ", offsetX)
	for _, blockLine := range block {
		rows = append(rows, left+blockLine)
	}

	return strings.Join(rows, "\n"), cursor
}

func (s Screen) lineLimit() int {
	termWidth := s.width - 2
	reactiveLimit := (termWidth * 6) / 10
	return int(math.Min(float64(maxLineLen), math.Max(float64(minLineLen), float64(reactiveLimit))))
}

// wrappedOffset maps a plain-text offset in the paragraph onto its wrapped
// line and column. The wrapper keeps the breakpoint space at the end of the
// line, so the line lengths already cover the whole paragraph.
func wrappedOffset(lines []string, offset int) (line, column int) {
	pos := 0
	for i, l := range lines {
		n := len([]rune(dropAnsiCodes(l)))
		if offset < pos+n || i == len(lines)-1 {
			return i, min(max(offset-pos, 0), n)
		}
		pos += n
	}
	return 0, 0
}
func renderEngineParagraph(engine *typing.Engine, lineLimit int, styles Styles) string {
	return renderParagraphParts(engine.Input(), engine.Target(), engine.Mistakes(), lineLimit, styles)
}

func renderEngineZenParagraph(engine *typing.Engine, lineLimit int, styles Styles) string {
	paragraph := renderInputZenMode(engine.Input(), styles)
	paragraph += renderCursorZenMode()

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
