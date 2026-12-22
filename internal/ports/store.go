package ports

import "time"

// UserStore is the account and identity slice of the store.
type UserStore interface {
	CreateUser(email, password, displayName string) (*ApplicationUser, error)
	AuthenticateUser(email, password string) (*ApplicationUser, error)
	EmailExists(email string) (bool, error)
	UpdateDisplayName(userID int64, displayName string) error
	ChangePassword(userID int64, currentPassword, newPassword string) error
	FindOrCreateSteamUser(steamID uint64, name string) (*ApplicationUser, error)
}

// ConfigStore is the settings slice of the store.
type ConfigStore interface {
	Config(userID int64) (UserConfig, error)
	UpdateConfig(userID int64, cfg UserConfig) error
}

// HistoryStore is the test history and lifetime stats slice of the store.
type HistoryStore interface {
	SaveTestRecord(record *TestRecord) error
	TestHistory(userID int64, limit int) ([]TestRecord, error)
	TestCount(userID int64) (int, error)
	LifetimeStats(userID int64) (LifetimeStats, error)
}

// LeaderboardStore is the ranking slice of the store. A zero since means all
// time.
type LeaderboardStore interface {
	Leaderboard(testType string, since time.Time, limit int) ([]LeaderboardEntry, error)
	PlayerRank(testType string, since time.Time, userID int64) (*RankedEntry, error)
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

// Store is everything a backend persists, in one interface.
type Store interface {
	UserStore
	ConfigStore
	HistoryStore
	LeaderboardStore
	DailyStore
}

// Stores holds the store interfaces the app runs on, one per concern. A
// backend may fill them all from one implementation.
type Stores struct {
	Users       UserStore
	Config      ConfigStore
	History     HistoryStore
	Leaderboard LeaderboardStore
	Daily       DailyStore
}
