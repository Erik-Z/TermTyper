// Package typing is the typing-test engine: it owns the text to type, the
// input buffer, mistakes, the cursor and the keystroke record, and turns them
// into a TestOutcome.
package typing

import (
	"sort"
	"time"
	"unicode"
)

// KeyPress is one entry in a test's keystroke record.
// Key is the typed rune, or '\b' for a deletion.
type KeyPress struct {
	Key       rune
	Timestamp int64 // milliseconds since the test started
}

// InputResult reports what the last accepted input did, so callers can react
// without reading the engine's state.
type InputResult struct {
	First    bool // first accepted input of the test
	Mistake  bool // the input did not match the target
	WordDone bool // the input completed a word, or the whole text
}

// Engine owns the state of one typing test.
type Engine struct {
	target   []rune
	input    []rune
	mistakes map[int]bool
	// rawInputCount and rawMistakesCnt are cumulative: they count every rune
	// typed and every wrong rune, including ones later corrected, so accuracy
	// does not improve by backspacing.
	rawInputCount  int
	rawMistakesCnt int
	record         []KeyPress
	started        bool
	zen            bool
}

// New returns an engine for typing target.
func New(target []rune) *Engine {
	return &Engine{
		target:   append([]rune(nil), target...),
		mistakes: make(map[int]bool),
	}
}

// NewZen returns an engine with no target, for zen mode.
func NewZen() *Engine {
	return &Engine{
		mistakes: make(map[int]bool),
		zen:      true,
	}
}

// Apply types r. In a normal test it is checked against the target and input
// past the end of the target is ignored; in zen mode it is accepted as is.
// at is the time since the test started and is used for the keystroke record.
func (e *Engine) Apply(r rune, at time.Duration) InputResult {
	if !e.zen && len(e.input) >= len(e.target) {
		return InputResult{}
	}

	res := e.accept(r)
	if e.zen {
		return res
	}

	pos := len(e.input) - 1
	e.record = append(e.record, KeyPress{Key: r, Timestamp: at.Milliseconds()})

	if r != e.target[pos] {
		e.mistakes[pos] = true
		e.rawMistakesCnt++
		res.Mistake = true
	}
	res.WordDone = r == ' ' || len(e.input) == len(e.target)
	return res
}

// Backspace deletes the last input rune. In a normal test it only works when
// there is a mistake to correct; zen mode always allows it.
func (e *Engine) Backspace(at time.Duration) {
	if len(e.input) == 0 {
		return
	}
	if !e.zen && len(e.mistakes) == 0 {
		return
	}

	e.input = e.input[:len(e.input)-1]
	delete(e.mistakes, len(e.input))

	if !e.zen {
		e.record = append(e.record, KeyPress{Key: '\b', Timestamp: at.Milliseconds()})
	}
}

// CtrlBackspace deletes the last word: any trailing spaces, then the run of
// non-space runes before them. Like Backspace, it needs a mistake in a normal
// test.
func (e *Engine) CtrlBackspace(at time.Duration) {
	if !e.zen && len(e.mistakes) == 0 {
		return
	}

	start := len(e.input)
	i := start
	for i > 0 && unicode.IsSpace(e.input[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(e.input[i-1]) {
		i--
	}

	deleted := start - i
	if deleted == 0 {
		return
	}

	e.input = e.input[:i]
	for pos := i; pos < start; pos++ {
		delete(e.mistakes, pos)
	}

	if !e.zen {
		for n := 0; n < deleted; n++ {
			e.record = append(e.record, KeyPress{Key: '\b', Timestamp: at.Milliseconds()})
		}
	}
}

// accept appends r to the buffer and reports the first input.
func (e *Engine) accept(r rune) InputResult {
	res := InputResult{}
	if !e.started {
		e.started = true
		res.First = true
	}
	e.input = append(e.input, r)
	e.rawInputCount++
	return res
}

// Done reports whether every target rune has been typed and the last one was
// correct.
func (e *Engine) Done() bool {
	return !e.zen &&
		len(e.input) > 0 &&
		len(e.input) == len(e.target) &&
		!e.mistakes[len(e.input)-1]
}

// Input returns the runes typed so far. The slice is read-only for callers.
func (e *Engine) Input() []rune { return e.input }

// Target returns the runes to type. The slice is read-only for callers.
func (e *Engine) Target() []rune { return e.target }

// Cursor returns the position of the cursor, which is always the end of the
// input.
func (e *Engine) Cursor() int { return len(e.input) }

// Mistakes returns the sorted positions of the current mistakes.
func (e *Engine) Mistakes() []int {
	positions := make([]int, 0, len(e.mistakes))
	for pos := range e.mistakes {
		positions = append(positions, pos)
	}
	sort.Ints(positions)
	return positions
}

// Record returns the keystroke record. The slice is read-only for callers.
func (e *Engine) Record() []KeyPress { return e.record }
