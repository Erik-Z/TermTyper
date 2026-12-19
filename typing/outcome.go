package typing

import (
	"math"
	"time"
)

// TestOutcome is the measured result of one typing test.
type TestOutcome struct {
	WPM           float64
	RawWPM        float64
	CPM           int
	Accuracy      float64
	Duration      time.Duration
	WPMEachSecond []float64
	RawInputCount int
	MistakesCount int
}

// Outcome measures the test after d has elapsed.
func (e *Engine) Outcome(d time.Duration) TestOutcome {
	minutes := d.Minutes()
	return TestOutcome{
		WPM:           netWPM(float64(len(e.input))/5, len(e.mistakes), minutes),
		RawWPM:        grossWPM(float64(e.rawInputCount)/5, minutes),
		CPM:           charsPerMinute(e.rawInputCount, minutes),
		Accuracy:      accuracy(e.rawMistakesCnt, e.rawInputCount),
		Duration:      d,
		WPMEachSecond: e.wpmEachSecond(d),
		RawInputCount: e.rawInputCount,
		MistakesCount: e.rawMistakesCnt,
	}
}

// wpmEachSecond rebuilds the test from its keystroke record and samples the
// net WPM at every whole second. It is deterministic: the same record always
// yields the same series.
func (e *Engine) wpmEachSecond(d time.Duration) []float64 {
	seconds := int(math.Ceil(d.Seconds()))
	if seconds <= 0 {
		return nil
	}

	replay := New(e.target)
	if e.zen {
		replay = NewZen()
	}

	series := make([]float64, 0, seconds)
	nextSecond := 1
	snapshot := func() {
		minutes := float64(nextSecond) / 60
		series = append(series, netWPM(float64(len(replay.input))/5, len(replay.mistakes), minutes))
		nextSecond++
	}

	for _, kp := range e.record {
		for nextSecond <= int(kp.Timestamp/1000) {
			snapshot()
		}
		at := time.Duration(kp.Timestamp) * time.Millisecond
		if kp.Key == '\b' {
			replay.Backspace(at)
		} else {
			replay.Apply(kp.Key, at)
		}
	}
	for nextSecond <= seconds {
		snapshot()
	}

	return series
}

func grossWPM(chars float64, elapsedMinutes float64) float64 {
	if elapsedMinutes <= 0 {
		return 0
	}
	return math.Max(0, chars/elapsedMinutes)
}

func netWPM(chars float64, mistakes int, elapsedMinutes float64) float64 {
	if elapsedMinutes <= 0 {
		return 0
	}
	return math.Max(0, chars/elapsedMinutes-float64(mistakes)/elapsedMinutes)
}

func charsPerMinute(chars int, elapsedMinutes float64) int {
	if elapsedMinutes <= 0 {
		return 0
	}
	return int(float64(chars) / elapsedMinutes)
}

func accuracy(mistakes int, rawInputCount int) float64 {
	if rawInputCount <= 0 {
		return 100
	}
	a := 100 - float64(mistakes)*100/float64(rawInputCount)
	return math.Min(100, math.Max(0, a))
}
