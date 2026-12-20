package database

import (
	"database/sql"
	"errors"
)

// ErrDailyAttemptExists means the player already attempted that day's
// challenge.
var ErrDailyAttemptExists = errors.New("daily challenge already attempted")

// ErrInvalidPassword means the supplied current password did not match.
var ErrInvalidPassword = errors.New("current password is incorrect")

// DailyEntry is one player's daily challenge result.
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

// DailyStore is the daily challenge slice of the store.
type DailyStore interface {
	// DailyAttempt returns the player's attempt for a day, nil when none.
	DailyAttempt(userID int64, day int64) (*DailyEntry, error)
	// SaveDailyAttempt records the one attempt of the day and adds its XP to
	// the player's lifetime stats. It returns ErrDailyAttemptExists when the
	// day is already taken.
	SaveDailyAttempt(entry *DailyEntry) error
	// DailyTop ranks a day's attempts by WPM, accuracy as tiebreaker.
	DailyTop(day int64, limit int) ([]DailyEntry, error)
}

func (s *SQLiteStore) DailyAttempt(userID int64, day int64) (*DailyEntry, error) {
	var e DailyEntry
	e.UserID = userID
	e.Day = day
	err := s.db.QueryRow(
		`SELECT wpm, accuracy, xp, duration_seconds, raw_chars, mistakes_count
		 FROM daily_attempts WHERE user_id = ? AND day = ?`,
		userID, day,
	).Scan(&e.WPM, &e.Accuracy, &e.XP, &e.Duration, &e.RawChars, &e.Mistakes)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *SQLiteStore) SaveDailyAttempt(entry *DailyEntry) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.Exec(
		`INSERT INTO daily_attempts
		(user_id, day, wpm, accuracy, xp, duration_seconds, raw_chars, mistakes_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(user_id, day) DO NOTHING`,
		entry.UserID, entry.Day, entry.WPM, entry.Accuracy, entry.XP,
		entry.Duration, entry.RawChars, entry.Mistakes,
	)
	if err != nil {
		return err
	}

	saved, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if saved == 0 {
		return ErrDailyAttemptExists
	}

	_, err = tx.Exec(
		`INSERT INTO user_stats
		(user_id, xp, tests, duration_seconds, words_typed, raw_chars, mistakes)
		VALUES (?, ?, 1, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			xp = xp + excluded.xp,
			tests = tests + 1,
			duration_seconds = duration_seconds + excluded.duration_seconds,
			words_typed = words_typed + excluded.words_typed,
			raw_chars = raw_chars + excluded.raw_chars,
			mistakes = mistakes + excluded.mistakes`,
		entry.UserID, entry.XP, entry.Duration, entry.RawChars/5, entry.RawChars, entry.Mistakes,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (s *SQLiteStore) DailyTop(day int64, limit int) ([]DailyEntry, error) {
	rows, err := s.db.Query(
		`SELECT d.user_id, COALESCE(NULLIF(u.display_name, ''), u.email),
		        d.day, d.wpm, d.accuracy, d.xp
		 FROM daily_attempts d
		 JOIN users u ON u.id = d.user_id
		 WHERE d.day = ?
		 ORDER BY d.wpm DESC, d.accuracy DESC
		 LIMIT ?`,
		day, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []DailyEntry
	for rows.Next() {
		var e DailyEntry
		if err := rows.Scan(&e.UserID, &e.Name, &e.Day, &e.WPM, &e.Accuracy, &e.XP); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
