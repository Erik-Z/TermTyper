package typing

import (
	"reflect"
	"testing"
	"time"
)

type op struct {
	kind string // "type", "backspace", "ctrl-backspace"
	r    rune
}

func runOps(target string, ops []op) *Engine {
	e := New([]rune(target))
	at := time.Duration(0)
	for _, o := range ops {
		switch o.kind {
		case "type":
			e.Apply(o.r, at)
		case "backspace":
			e.Backspace(at)
		case "ctrl-backspace":
			e.CtrlBackspace(at)
		}
		at += 100 * time.Millisecond
	}
	return e
}

func TestEngineSequences(t *testing.T) {
	tests := []struct {
		name            string
		target          string
		ops             []op
		wantInput       string
		wantMistakes    []int
		wantRaw         int
		wantMistakesCnt int
		wantDone        bool
	}{
		{
			name:   "types the whole target",
			target: "hello",
			ops: []op{
				{"type", 'h'}, {"type", 'e'}, {"type", 'l'}, {"type", 'l'}, {"type", 'o'},
			},
			wantInput:    "hello",
			wantMistakes: []int{},
			wantRaw:      5,
			wantDone:     true,
		},
		{
			name:   "records mistakes by position",
			target: "hello",
			ops: []op{
				{"type", 'h'}, {"type", 'x'}, {"type", 'l'},
			},
			wantInput:       "hxl",
			wantMistakes:    []int{1},
			wantRaw:         3,
			wantMistakesCnt: 1,
		},
		{
			name:   "backspace removes a mistake",
			target: "hello",
			ops: []op{
				{"type", 'h'}, {"type", 'x'}, {"backspace", 0},
			},
			wantInput:       "h",
			wantMistakes:    []int{},
			wantRaw:         2,
			wantMistakesCnt: 1,
		},
		{
			name:   "backspace does nothing without a mistake",
			target: "hello",
			ops: []op{
				{"type", 'h'}, {"type", 'e'}, {"backspace", 0},
			},
			wantInput:    "he",
			wantMistakes: []int{},
			wantRaw:      2,
		},
		{
			name:   "backspace on empty buffer is a no-op",
			target: "hello",
			ops: []op{
				{"backspace", 0}, {"backspace", 0},
			},
			wantInput:    "",
			wantMistakes: []int{},
			wantRaw:      0,
		},
		{
			name:   "input past the target is ignored",
			target: "hi",
			ops: []op{
				{"type", 'h'}, {"type", 'i'}, {"type", 'x'},
			},
			wantInput:    "hi",
			wantMistakes: []int{},
			wantRaw:      2,
			wantDone:     true,
		},
		{
			name:   "ctrl+backspace deletes the last word",
			target: "hello world",
			ops: []op{
				{"type", 'h'}, {"type", 'e'}, {"type", 'l'}, {"type", 'l'}, {"type", 'o'},
				{"type", ' '},
				{"type", 'w'}, {"type", 'x'}, {"type", 'r'}, {"type", 'l'}, {"type", 'd'},
				{"ctrl-backspace", 0},
			},
			wantInput:       "hello ",
			wantMistakes:    []int{},
			wantRaw:         11,
			wantMistakesCnt: 1,
		},
		{
			name:   "ctrl+backspace takes punctuation with the word",
			target: "hello,",
			ops: []op{
				{"type", 'h'}, {"type", 'e'}, {"type", 'l'}, {"type", 'l'}, {"type", 'o'}, {"type", 'x'},
				{"ctrl-backspace", 0},
			},
			wantInput:       "",
			wantMistakes:    []int{},
			wantRaw:         6,
			wantMistakesCnt: 1,
		},
		{
			name:   "ctrl+backspace after a space deletes space and word",
			target: "a b",
			ops: []op{
				{"type", 'a'}, {"type", 'x'}, {"type", ' '},
				{"ctrl-backspace", 0},
			},
			wantInput:       "",
			wantMistakes:    []int{},
			wantRaw:         3,
			wantMistakesCnt: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := runOps(tt.target, tt.ops)

			if got := string(e.Input()); got != tt.wantInput {
				t.Errorf("input = %q, want %q", got, tt.wantInput)
			}
			if got := e.Mistakes(); !reflect.DeepEqual(got, tt.wantMistakes) {
				t.Errorf("mistakes = %v, want %v", got, tt.wantMistakes)
			}
			if got := e.rawInputCount; got != tt.wantRaw {
				t.Errorf("rawInputCount = %d, want %d", got, tt.wantRaw)
			}
			if got := e.rawMistakesCnt; got != tt.wantMistakesCnt {
				t.Errorf("rawMistakesCnt = %d, want %d", got, tt.wantMistakesCnt)
			}
			if got := e.Done(); got != tt.wantDone {
				t.Errorf("Done() = %v, want %v", got, tt.wantDone)
			}
		})
	}
}

func TestInputResult(t *testing.T) {
	e := New([]rune("hi there"))

	if res := e.Apply('h', 0); !res.First || res.Mistake || res.WordDone {
		t.Errorf("first input = %+v, want First only", res)
	}
	if res := e.Apply('i', 0); res.First || res.WordDone {
		t.Errorf("second input = %+v, want no First and no WordDone", res)
	}
	if res := e.Apply(' ', 0); !res.WordDone || res.Mistake {
		t.Errorf("space = %+v, want WordDone", res)
	}
	if res := e.Apply('x', 0); !res.Mistake {
		t.Errorf("wrong input = %+v, want Mistake", res)
	}

	full := New([]rune("a"))
	full.Apply('a', 0)
	if res := full.Apply('b', 0); res != (InputResult{}) {
		t.Errorf("input past target = %+v, want zero result", res)
	}
}

func TestZen(t *testing.T) {
	e := NewZen()

	if res := e.Apply('q', 0); !res.First {
		t.Errorf("first zen input = %+v, want First", res)
	}
	e.Apply('x', time.Second)

	if got := string(e.Input()); got != "qx" {
		t.Errorf("input = %q, want %q", got, "qx")
	}
	if got := len(e.Mistakes()); got != 0 {
		t.Errorf("mistakes = %d, want 0", got)
	}
	if got := len(e.Record()); got != 0 {
		t.Errorf("record = %d, want 0 (zen is not recorded)", got)
	}
	if e.Done() {
		t.Error("Done() = true in zen mode, want false")
	}

	e.Backspace(0)
	if got := string(e.Input()); got != "q" {
		t.Errorf("input after backspace = %q, want %q", got, "q")
	}
}

func TestRecord(t *testing.T) {
	e := New([]rune("ab"))
	e.Apply('x', 150*time.Millisecond)
	e.Backspace(420 * time.Millisecond)

	want := []KeyPress{
		{Key: 'x', Timestamp: 150},
		{Key: '\b', Timestamp: 420},
	}
	if got := e.Record(); !reflect.DeepEqual(got, want) {
		t.Errorf("record = %v, want %v", got, want)
	}
}

func TestCtrlBackspaceRecordsOneDeletionPerRune(t *testing.T) {
	e := New([]rune("hello world"))
	for _, r := range "hello wxrld" {
		e.Apply(r, 0)
	}
	e.CtrlBackspace(time.Second)

	want := []KeyPress{
		{Key: 'h'}, {Key: 'e'}, {Key: 'l'}, {Key: 'l'}, {Key: 'o'}, {Key: ' '},
		{Key: 'w'}, {Key: 'x'}, {Key: 'r'}, {Key: 'l'}, {Key: 'd'},
		{Key: '\b', Timestamp: 1000}, {Key: '\b', Timestamp: 1000},
		{Key: '\b', Timestamp: 1000}, {Key: '\b', Timestamp: 1000},
		{Key: '\b', Timestamp: 1000},
	}
	if got := e.Record(); !reflect.DeepEqual(got, want) {
		t.Errorf("record = %v, want %v", got, want)
	}
}

func TestDoneNeedsCorrectLastRune(t *testing.T) {
	e := New([]rune("hi"))
	e.Apply('h', 0)
	e.Apply('x', 0)

	if e.Done() {
		t.Error("Done() = true with a mistake on the last rune, want false")
	}
}

func TestOutcomeMetrics(t *testing.T) {
	target := []rune("abcdefghij")
	e := New(target)
	for i, r := range target {
		if i == 2 {
			e.Apply('x', 0)
			continue
		}
		e.Apply(r, 0)
	}

	o := e.Outcome(30 * time.Second) // half a minute

	if o.WPM != 2 {
		t.Errorf("WPM = %v, want 2", o.WPM)
	}
	if o.RawWPM != 4 {
		t.Errorf("RawWPM = %v, want 4", o.RawWPM)
	}
	if o.CPM != 20 {
		t.Errorf("CPM = %d, want 20", o.CPM)
	}
	if o.Accuracy != 90 {
		t.Errorf("Accuracy = %v, want 90", o.Accuracy)
	}
	if o.RawInputCount != 10 || o.MistakesCount != 1 {
		t.Errorf("counts = (%d, %d), want (10, 1)", o.RawInputCount, o.MistakesCount)
	}
}

func TestOutcomeGuards(t *testing.T) {
	o := New([]rune("abc")).Outcome(0)
	if o.WPM != 0 || o.RawWPM != 0 || o.CPM != 0 {
		t.Errorf("zero-duration outcome = %+v, want zero rates", o)
	}

	// A corrected mistake still counts against accuracy.
	e := New([]rune("ab"))
	e.Apply('a', 0)
	e.Apply('x', 0)
	e.Backspace(0)
	o = e.Outcome(time.Minute)
	if o.Accuracy != 50 {
		t.Errorf("accuracy after correcting one of two keystrokes = %v, want 50", o.Accuracy)
	}
	if o.WPM < 0 || o.RawWPM < 0 {
		t.Errorf("negative rates: %+v", o)
	}
}

func TestWPMEachSecondIsDerivedFromRecord(t *testing.T) {
	e := New([]rune("abcdefghij"))
	at := time.Duration(0)
	for _, r := range "abcde" {
		e.Apply(r, at)
		at += 500 * time.Millisecond
	}

	got := e.Outcome(3 * time.Second).WPMEachSecond
	want := []float64{24, 24, 20}

	if len(got) != len(want) {
		t.Fatalf("series = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("series[%d] = %v, want %v (series %v)", i, got[i], want[i], got)
		}
	}
}

func TestDoneNeedsACorrectBuffer(t *testing.T) {
	e := New([]rune("hi"))
	e.Apply('x', 0)
	e.Apply('i', 0)

	if e.Done() {
		t.Error("Done() = true with an uncorrected mistake, want false")
	}

	e.Backspace(0)
	e.Backspace(0)
	e.Apply('h', 0)
	e.Apply('i', 0)

	if !e.Done() {
		t.Error("Done() = false after correcting the mistake, want true")
	}
}

func TestProgressIgnoresMistakes(t *testing.T) {
	e := New([]rune("abc"))
	e.Apply('a', 0)
	e.Apply('x', 0) // mistake at position 1
	e.Apply('c', 0)

	if got := e.Progress(); got != 1 {
		t.Errorf("Progress() = %d, want 1 (a mistake must not advance it)", got)
	}

	e.Backspace(0) // drop the wrong c
	e.Backspace(0) // drop the wrong x
	e.Apply('b', 0)

	if got := e.Progress(); got != 2 {
		t.Errorf("Progress() = %d, want 2 after correcting", got)
	}
}
