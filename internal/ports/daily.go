package ports

import "errors"

// ErrDailyAttemptExists means the player already attempted that day's
// challenge.
var ErrDailyAttemptExists = errors.New("daily challenge already attempted")

// ErrInvalidPassword means the supplied current password did not match.
var ErrInvalidPassword = errors.New("current password is incorrect")

// DailyEntry is one player's attempt at a day's challenge.
type DailyEntry struct {
	UserID   int64
	Name     string
	Day      int64
	WPM      float64
	Accuracy float64
	XP       int
	Duration float64 // seconds
	RawChars int
	Mistakes int
}
