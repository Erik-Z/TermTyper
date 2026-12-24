package stats

import (
	"testing"
	"time"

	"termtyper/internal/ports"
)

func TestLevelForXP(t *testing.T) {
	tests := []struct {
		name string
		xp   int
		want Level
	}{
		{"no xp yet", 0, Level{Number: 1, XP: 0, Into: 0, Required: 100}},
		{"partway through level 1", 40, Level{Number: 1, XP: 40, Into: 40, Required: 100}},
		{"exactly level 2", 100, Level{Number: 2, XP: 100, Into: 0, Required: 200}},
		{"partway through level 2", 150, Level{Number: 2, XP: 150, Into: 50, Required: 200}},
		{"exactly level 3", 300, Level{Number: 3, XP: 300, Into: 0, Required: 300}},
		{"negative clamps", -5, Level{Number: 1, XP: 0, Into: 0, Required: 100}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LevelForXP(tt.xp); got != tt.want {
				t.Errorf("LevelForXP(%d) = %+v, want %+v", tt.xp, got, tt.want)
			}
		})
	}
}

func TestXPForTest(t *testing.T) {
	tests := []struct {
		name       string
		wordsTyped int
		accuracy   float64
		want       int
	}{
		{"perfect", 100, 100, 200},
		{"scaled by accuracy", 50, 80, 80},
		{"accuracy capped", 100, 150, 200},
		{"negative accuracy floors", 100, -10, 0},
		{"no words", 0, 100, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := XPForTest(tt.wordsTyped, tt.accuracy); got != tt.want {
				t.Errorf("XPForTest(%v, %v) = %d, want %d", tt.wordsTyped, tt.accuracy, got, tt.want)
			}
		})
	}
}

func TestFromHistory(t *testing.T) {
	records := []ports.TestRecord{
		{TestType: "words", WPM: 80, Accuracy: 90, Duration: 30, WordsTyped: 60, RawChars: 300, MistakesCount: 5, CreatedAt: time.Now()},
		{TestType: "timer", WPM: 60, Accuracy: 100, Duration: 30, WordsTyped: 40, RawChars: 200, MistakesCount: 1, CreatedAt: time.Now()},
	}

	report := FromHistory(records)

	if report.Tests != 2 {
		t.Errorf("tests = %d, want 2", report.Tests)
	}
	if report.BestWPM != 80 {
		t.Errorf("best = %v, want 80", report.BestWPM)
	}
	if report.AvgWPM != 70 {
		t.Errorf("avg = %v, want 70", report.AvgWPM)
	}
	if report.AvgAccuracy != 95 {
		t.Errorf("accuracy = %v, want 95", report.AvgAccuracy)
	}
	if report.TotalTime != time.Minute {
		t.Errorf("time = %v, want 1m", report.TotalTime)
	}
	if report.TotalWords != 100 || report.TotalChars != 500 || report.Mistakes != 6 {
		t.Errorf("totals = (%d, %d, %d), want (100, 500, 6)", report.TotalWords, report.TotalChars, report.Mistakes)
	}
	if report.Level.XP != 188 { // 60*0.9 + 40*1.0, doubled
		t.Errorf("xp = %d, want 188", report.Level.XP)
	}
	if len(report.ByType) != 2 {
		t.Fatalf("type breakdown = %d entries, want 2", len(report.ByType))
	}
	// Newest first in, chronological out.
	if len(report.RecentWPM) != 2 || report.RecentWPM[0] != 60 || report.RecentWPM[1] != 80 {
		t.Errorf("recent = %v, want [60 80]", report.RecentWPM)
	}
}

func TestWithLifetime(t *testing.T) {
	report := FromHistory([]ports.TestRecord{
		{TestType: "timer", WPM: 60, Accuracy: 100, Duration: 30, WordsTyped: 40, RawChars: 200, MistakesCount: 1},
	})
	lifetime := ports.LifetimeStats{XP: 300, Tests: 9, Duration: 90, Words: 100, Chars: 500, Mistakes: 4}

	merged := report.WithLifetime(lifetime)

	if merged.Tests != 9 {
		t.Errorf("tests = %d, want 9", merged.Tests)
	}
	if merged.TotalTime != 90*time.Second {
		t.Errorf("time = %v, want 90s", merged.TotalTime)
	}
	if merged.Level.Number != 3 {
		t.Errorf("level = %d, want 3", merged.Level.Number)
	}
	if merged.AvgWPM != report.AvgWPM {
		t.Error("history analytics should survive the merge")
	}

	if got := report.WithLifetime(ports.LifetimeStats{}); got.Tests != 1 {
		t.Errorf("zero lifetime overrode the report: tests = %d", got.Tests)
	}
}

func TestFromHistoryEmpty(t *testing.T) {
	report := FromHistory(nil)

	if report.Tests != 0 {
		t.Errorf("tests = %d, want 0", report.Tests)
	}
	if report.Level.Number != 1 || report.Level.Required != 100 {
		t.Errorf("level = %+v, want level 1 needing 100", report.Level)
	}
}

func TestConsistency(t *testing.T) {
	steady := []ports.TestRecord{{WPM: 70}, {WPM: 70}, {WPM: 70}}
	if got := consistency(steady); got != 100 {
		t.Errorf("steady consistency = %v, want 100", got)
	}

	streaky := []ports.TestRecord{{WPM: 30}, {WPM: 110}}
	if got := consistency(streaky); got >= 100 {
		t.Errorf("streaky consistency = %v, want below 100", got)
	}
}
