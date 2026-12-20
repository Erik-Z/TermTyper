// Package challenge picks the daily typing challenge from an embedded corpus.
package challenge

import (
	_ "embed"
	"strings"
	"time"
)

//go:embed quotes.txt
var corpusData string

// corpus is the passage list, in rotation order.
var corpus = loadCorpus(corpusData)

func loadCorpus(data string) []string {
	var out []string
	for _, line := range strings.Split(data, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Corpus returns the passages in rotation order. The slice is read-only.
func Corpus() []string { return corpus }

// DayIndex is the UTC day number since the epoch. Everyone gets the same
// challenge on the same UTC day.
func DayIndex(t time.Time) int64 {
	y, mo, d := t.UTC().Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// ForDay returns the passage for that day, rotating through the corpus.
func ForDay(t time.Time) string {
	if len(corpus) == 0 {
		return ""
	}
	idx := DayIndex(t) % int64(len(corpus))
	if idx < 0 {
		idx += int64(len(corpus))
	}
	return corpus[idx]
}

// NextReset is the next UTC midnight, when a new challenge unlocks.
func NextReset(t time.Time) time.Time {
	now := t.UTC()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
}
