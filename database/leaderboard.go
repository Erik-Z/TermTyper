package database

import (
	"database/sql"
	"time"
)

// LeaderboardEntry is one player's best test in a mode and window.
type LeaderboardEntry struct {
	UserID     int64
	Name       string
	WPM        float64
	Accuracy   float64
	AchievedAt time.Time
}

type RankedEntry struct {
	Rank int
	LeaderboardEntry
}

type LeaderboardStore interface {
	Leaderboard(testType string, since time.Time, limit int) ([]LeaderboardEntry, error)
	PlayerRank(testType string, since time.Time, userID int64) (*RankedEntry, error)
}

const sqliteTimeLayout = "2006-01-02 15:04:05"

const leaderboardBase = `
WITH best AS (
	SELECT user_id, wpm, accuracy, created_at,
		ROW_NUMBER() OVER (
			PARTITION BY user_id
			ORDER BY wpm DESC, accuracy DESC, created_at ASC
		) AS rn
	FROM test_history
	WHERE test_type = ? AND created_at >= ?
)`

func (s *SQLiteStore) Leaderboard(testType string, since time.Time, limit int) ([]LeaderboardEntry, error) {
	if since.IsZero() {
		return s.allTimeLeaderboard(testType, limit)
	}

	rows, err := s.db.Query(leaderboardBase+`
SELECT b.user_id, COALESCE(NULLIF(u.display_name, ''), u.email), b.wpm, b.accuracy, b.created_at
FROM best b
JOIN users u ON u.id = b.user_id
WHERE b.rn = 1
ORDER BY b.wpm DESC, b.accuracy DESC
LIMIT ?`,
		testType, since.UTC().Format(sqliteTimeLayout), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanLeaderboard(rows)
}

func (s *SQLiteStore) allTimeLeaderboard(testType string, limit int) ([]LeaderboardEntry, error) {
	rows, err := s.db.Query(`
SELECT b.user_id, COALESCE(NULLIF(u.display_name, ''), u.email), b.wpm, b.accuracy, b.achieved_at
FROM personal_bests b
JOIN users u ON u.id = b.user_id
WHERE b.test_type = ?
ORDER BY b.wpm DESC, b.accuracy DESC
LIMIT ?`, testType, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanLeaderboard(rows)
}

func scanLeaderboard(rows *sql.Rows) ([]LeaderboardEntry, error) {
	var entries []LeaderboardEntry
	for rows.Next() {
		var e LeaderboardEntry
		if err := rows.Scan(&e.UserID, &e.Name, &e.WPM, &e.Accuracy, &e.AchievedAt); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

func (s *SQLiteStore) PlayerRank(testType string, since time.Time, userID int64) (*RankedEntry, error) {
	var (
		row *sql.Row
	)
	if since.IsZero() {
		row = s.db.QueryRow(`
WITH ranked AS (
	SELECT RANK() OVER (ORDER BY wpm DESC, accuracy DESC) AS rank, user_id, wpm, accuracy, achieved_at
	FROM personal_bests
	WHERE test_type = ?
)
SELECT r.rank, r.user_id, COALESCE(NULLIF(u.display_name, ''), u.email), r.wpm, r.accuracy, r.achieved_at
FROM ranked r
JOIN users u ON u.id = r.user_id
WHERE r.user_id = ?`, testType, userID)
	} else {
		row = s.db.QueryRow(leaderboardBase+`,
ranked AS (
	SELECT RANK() OVER (ORDER BY wpm DESC, accuracy DESC) AS rank, user_id, wpm, accuracy, created_at
	FROM best
	WHERE rn = 1
)
SELECT r.rank, r.user_id, COALESCE(NULLIF(u.display_name, ''), u.email), r.wpm, r.accuracy, r.created_at
FROM ranked r
JOIN users u ON u.id = r.user_id
WHERE r.user_id = ?`,
			testType, since.UTC().Format(sqliteTimeLayout), userID)
	}

	var entry RankedEntry
	err := row.Scan(&entry.Rank, &entry.UserID, &entry.Name, &entry.WPM, &entry.Accuracy, &entry.AchievedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entry, nil
}
