package challenge

import (
	"strings"
	"testing"
	"time"
)

func TestForDayIsStableWithinADay(t *testing.T) {
	morning := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	evening := time.Date(2026, 12, 20, 23, 59, 59, 0, time.UTC)

	if ForDay(morning) != ForDay(evening) {
		t.Error("the challenge must not change within a UTC day")
	}
}

func TestForDayRotates(t *testing.T) {
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	next := day.AddDate(0, 0, 1)

	if ForDay(day) == ForDay(next) {
		t.Error("consecutive days should differ")
	}
	if got, want := ForDay(day.AddDate(0, 0, len(Corpus()))), ForDay(day); got != want {
		t.Error("the rotation should wrap after the whole corpus")
	}
}

func TestNextReset(t *testing.T) {
	late := time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC)
	want := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)

	if got := NextReset(late); !got.Equal(want) {
		t.Errorf("NextReset = %v, want %v", got, want)
	}
}

func TestCorpusIsTypable(t *testing.T) {
	quotes := Corpus()
	if len(quotes) < 900 {
		t.Fatalf("corpus has %d passages, want at least 900", len(quotes))
	}

	seen := make(map[string]bool, len(quotes))
	for i, q := range quotes {
		for _, r := range q {
			if r < 32 || r > 126 {
				t.Fatalf("passage %d has an untypable rune %q: %q", i, r, q)
			}
		}
		words := len(strings.Fields(q))
		if words < 20 || words > 120 {
			t.Errorf("passage %d has %d words, want 20..120", i, words)
		}
		if seen[q] {
			t.Errorf("passage %d is a duplicate", i)
		}
		seen[q] = true
	}
}
