package ports

import "time"

type UserStore interface {
	CreateUser(email, password, displayName string) (*ApplicationUser, error)
	AuthenticateUser(email, password string) (*ApplicationUser, error)
	EmailExists(email string) (bool, error)
	UpdateDisplayName(userID int64, displayName string) error
	ChangePassword(userID int64, currentPassword, newPassword string) error
	FindOrCreateSteamUser(steamID uint64, name string) (*ApplicationUser, error)
}

type ConfigStore interface {
	Config(userID int64) (UserConfig, error)
	UpdateConfig(userID int64, cfg UserConfig) error
}

type HistoryStore interface {
	SaveTestRecord(record *TestRecord) error
	TestHistory(userID int64, limit int) ([]TestRecord, error)
	TestCount(userID int64) (int, error)
	LifetimeStats(userID int64) (LifetimeStats, error)
	AddLifetimeStats(userID int64, xp int, duration time.Duration, wordsTyped, rawChars, mistakes int) error
}

type LeaderboardStore interface {
	Leaderboard(testType string, since time.Time, limit int) ([]LeaderboardEntry, error)
	PlayerRank(testType string, since time.Time, userID int64) (*RankedEntry, error)
}

type DailyStore interface {
	DailyAttempt(userID int64, day int64) (*DailyEntry, error)
	SaveDailyAttempt(entry *DailyEntry) error
	DailyTop(day int64, limit int) ([]DailyEntry, error)
}

type Store interface {
	UserStore
	ConfigStore
	HistoryStore
	LeaderboardStore
	DailyStore
}

type Stores struct {
	Users       UserStore
	Config      ConfigStore
	History     HistoryStore
	Leaderboard LeaderboardStore
	Daily       DailyStore
}
