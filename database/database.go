package database

// Stores holds the store interfaces the app runs on.
type Stores struct {
	Users       UserStore
	Config      ConfigStore
	History     HistoryStore
	Leaderboard LeaderboardStore
	Daily       DailyStore
}

func InitDB() Stores {
	db, err := initUserDB()
	if err != nil {
		panic(err)
	}

	store := NewSQLiteStore(db)
	return Stores{
		Users:       store,
		Config:      store,
		History:     store,
		Leaderboard: store,
		Daily:       store,
	}
}
