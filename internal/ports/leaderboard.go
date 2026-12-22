package ports

import "time"

// LeaderboardEntry is one player's best result on a leaderboard.
type LeaderboardEntry struct {
	UserID     int64
	Name       string
	WPM        float64
	Accuracy   float64
	AchievedAt time.Time
}

// RankedEntry is a leaderboard entry with its position.
type RankedEntry struct {
	Rank int
	LeaderboardEntry
}
