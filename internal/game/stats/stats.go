// Package stats turns a user's test history into typing analytics and a
// Monkeytype-style level.
package stats

import (
	"math"
	"sort"
	"time"

	"termtyper/internal/ports"
)

type Report struct {
	Tests       int
	TotalTime   time.Duration
	TotalWords  int
	TotalChars  int
	Mistakes    int
	BestWPM     float64
	AvgWPM      float64
	AvgAccuracy float64
	Consistency float64
	Level       Level
	ByType      []TypeStats
	RecentWPM   []float64
}

type Level struct {
	Number   int
	XP       int
	Into     int
	Required int
}

type TypeStats struct {
	TestType string
	Tests    int
	AvgWPM   float64
	BestWPM  float64
}

const recentCount = 24

// FromHistory computes the report from the stored records. The store returns
// newest first; RecentWPM is reversed back into chronological order.
func FromHistory(records []ports.TestRecord) Report {
	report := Report{Level: LevelForXP(0)}
	if len(records) == 0 {
		return report
	}

	var wpmSum, accuracySum float64
	byType := map[string]*TypeStats{}
	xp := 0

	for _, r := range records {
		report.Tests++
		report.TotalTime += time.Duration(r.Duration * float64(time.Second))
		report.TotalWords += r.WordsTyped
		report.TotalChars += r.RawChars
		report.Mistakes += r.MistakesCount
		wpmSum += r.WPM
		accuracySum += r.Accuracy
		if r.WPM > report.BestWPM {
			report.BestWPM = r.WPM
		}
		xp += XPForTest(r.WordsTyped, r.Accuracy)

		ts := byType[r.TestType]
		if ts == nil {
			ts = &TypeStats{TestType: r.TestType}
			byType[r.TestType] = ts
		}
		ts.Tests++
		ts.AvgWPM += r.WPM
		if r.WPM > ts.BestWPM {
			ts.BestWPM = r.WPM
		}
	}

	report.AvgWPM = wpmSum / float64(len(records))
	report.AvgAccuracy = accuracySum / float64(len(records))
	report.Consistency = consistency(records)
	report.Level = LevelForXP(xp)

	for _, ts := range byType {
		ts.AvgWPM /= float64(ts.Tests)
		report.ByType = append(report.ByType, *ts)
	}
	sort.Slice(report.ByType, func(i, j int) bool {
		return report.ByType[i].TestType < report.ByType[j].TestType
	})

	for i := len(records) - 1; i >= 0 && len(report.RecentWPM) < recentCount; i-- {
		report.RecentWPM = append(report.RecentWPM, records[i].WPM)
	}

	return report
}

// WithLifetime replaces the activity totals and level with the persistent
// lifetime counters, which outlive pruned history. A zero lifetime (no row
// yet) leaves the history-derived report untouched.
func (r Report) WithLifetime(l ports.LifetimeStats) Report {
	if l.Tests == 0 {
		return r
	}
	r.Tests = l.Tests
	r.TotalTime = time.Duration(l.Duration * float64(time.Second))
	r.TotalWords = l.Words
	r.TotalChars = l.Chars
	r.Mistakes = l.Mistakes
	r.Level = LevelForXP(l.XP)
	return r
}

func XPForTest(wordsTyped int, accuracy float64) int {
	accuracy = math.Min(math.Max(accuracy, 0), 100)
	if wordsTyped <= 0 {
		return 0
	}
	return int(math.Round(float64(wordsTyped) * accuracy / 100 * 2))
}

func LevelForXP(xp int) Level {
	if xp < 0 {
		xp = 0
	}
	level := 1
	remaining := xp
	for {
		required := 100 * level
		if remaining < required {
			return Level{Number: level, XP: xp, Into: remaining, Required: required}
		}
		remaining -= required
		level++
	}
}

// consistency is 100 minus the coefficient of variation of test WPMs, floored
// at zero: steady typists score high, streaky ones low.
func consistency(records []ports.TestRecord) float64 {
	if len(records) < 2 {
		return 100
	}
	var sum float64
	for _, r := range records {
		sum += r.WPM
	}
	mean := sum / float64(len(records))
	if mean == 0 {
		return 0
	}
	var squares float64
	for _, r := range records {
		d := r.WPM - mean
		squares += d * d
	}
	stddev := math.Sqrt(squares / float64(len(records)))
	return math.Max(0, 100*(1-stddev/mean))
}
