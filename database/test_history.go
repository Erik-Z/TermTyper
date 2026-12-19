package database

import (
	"time"
)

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
}

const maxTestHistory = 1000
