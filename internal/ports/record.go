package ports

import "time"

// TestRecord is one completed test as stored in the history.
type TestRecord struct {
	ID            int64
	UserID        int64
	TestType      string
	TestValue     int
	Duration      float64
	WPM           float64
	WordsTyped    int
	Accuracy      float64
	IsPunctuation bool
	RawChars      int
	MistakesCount int
	CreatedAt     time.Time

	XP int
}

// LifetimeStats is the persistent counters that outlive pruned history.
type LifetimeStats struct {
	XP       int
	Tests    int
	Duration float64 // seconds
	Words    int
	Chars    int
	Mistakes int
}
