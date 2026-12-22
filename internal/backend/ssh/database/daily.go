package database

import (
	"database/sql"
	"termtyper/internal/ports"
)

func (s *SQLiteStore) DailyAttempt(userID int64, day int64) (*ports.DailyEntry, error) {
	var e ports.DailyEntry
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

func (s *SQLiteStore) SaveDailyAttempt(entry *ports.DailyEntry) error {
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
		return ports.ErrDailyAttemptExists
	}

	// The daily attempt is also a test: it feeds history, lifetime stats and
	// the profile analytics exactly once.
	record := &ports.TestRecord{
		UserID:        entry.UserID,
		TestType:      "daily",
		Duration:      entry.Duration,
		WPM:           entry.WPM,
		WordsTyped:    entry.RawChars / 5,
		Accuracy:      entry.Accuracy,
		RawChars:      entry.RawChars,
		MistakesCount: entry.Mistakes,
		XP:            entry.XP,
	}
	if err := saveTestTx(tx, record); err != nil {
		return err
	}

	return tx.Commit()
}

func (s *SQLiteStore) DailyTop(day int64, limit int) ([]ports.DailyEntry, error) {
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

	var entries []ports.DailyEntry
	for rows.Next() {
		var e ports.DailyEntry
		if err := rows.Scan(&e.UserID, &e.Name, &e.Day, &e.WPM, &e.Accuracy, &e.XP); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}
