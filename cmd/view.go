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
	"github.com/muesli/reflow/indent"
	"github.com/muesli/reflow/wordwrap"
)

var lineLenLimit int
var minLineLen int = 5
var maxLineLen int = 40
var resultsStyle = lipgloss.NewStyle().
	Align(lipgloss.Center).
	PaddingTop(1).
	PaddingBottom(1).
	PaddingLeft(5).
	PaddingRight(5)

func (m model) View() tea.View {
	m.session.mu.Lock()
	defer m.session.mu.Unlock()

	termWidth := m.width - 2
	reactiveLimit := (termWidth * 6) / 10
	lineLenLimit = int(math.Min(float64(maxLineLen), math.Max(float64(minLineLen), float64(reactiveLimit))))

	v := tea.NewView(m.stateMachine.Render(&m))
	v.AltScreen = true
	return v
}

func renderEngineParagraph(engine *typing.Engine, lineLimit int, styles Styles) string {
	return renderParagraphParts(engine.Input(), engine.Target(), engine.Mistakes(), lineLimit, styles)
}

func renderParagraphParts(input, target []rune, mistakesAt []int, lineLimit int, styles Styles) string {
	paragraph := renderInput(input, mistakesAt, target, styles)
	paragraph += renderCursor(input, target, styles)
	paragraph += renderWordsToEnter(input, target, styles)

	return wrapParagraph(paragraph, lineLimit)
}

func renderEngineZenParagraph(engine *typing.Engine, lineLimit int, styles Styles) string {
	paragraph := renderInputZenMode(engine.Input(), styles)
	paragraph += renderCursorZenMode(styles)

	return wrapParagraph(paragraph, lineLimit)
}

func renderCursorZenMode(styles Styles) string {
	return style(" ", styles.cursor)
}

func renderInputZenMode(input []rune, styles Styles) string {
	var output strings.Builder
	output.WriteString(styleAll(input, styles.correct))
	return output.String()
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

	return style(string(wordsToEnter), styles.toEnter)
}

func positionVertically(termHeight int) string {
	var acc strings.Builder

	for i := 0; i < termHeight/2-3; i++ {
		acc.WriteRune('\n')
	}

	return acc.String()
}

func (m model) indent(block string, indentBy uint) string {
	indentedBlock := indent.String(block, indentBy)

	return indentedBlock
}

func wrapParagraph(paragraph string, lineLimit int) string {
	paragraph = strings.ReplaceAll(paragraph, " ", "💩")

	f := wordwrap.NewWriter(lineLimit)
	f.Breakpoints = []rune{'💩'}
	f.KeepNewlines = false
	f.Write([]byte(paragraph))
	f.Close()

	paragraph = strings.ReplaceAll(f.String(), "💩", " ")

	return paragraph
}

func wrapWithCursor(shouldWrap bool, line string, stringStyle StringStyle) string {
	cursor := " "
	cursorClose := " "
	if shouldWrap {
		cursor = style(">", stringStyle)
		cursorClose = style("<", stringStyle)
	}
	return fmt.Sprintf("%s %s %s", cursor, line, cursorClose)
}

func findCursorLine(lines []string, cursorAt int) int {
	lenAcc := 0
	cursorLine := 0

	for _, line := range lines {
		lineLen := len(dropAnsiCodes(line))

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

func style(str string, style StringStyle) string {
	return style(str).String()
}

func styleAll(runes []rune, style StringStyle) string {
	var acc strings.Builder

	for idx, char := range runes {
		_ = idx
		acc.WriteString(style(string(char)).String())
	}

	return acc.String()
}

func dropAnsiCodes(colored string) string {
	m := regexp.MustCompile("\x1b\\[[0-9;]*m")

	return m.ReplaceAllString(colored, "")
}
