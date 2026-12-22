package database

import "termtyper/internal/ports"

func InitDB() (ports.Stores, error) {
	return Open("./data/users.db")
}

// Open opens (creating and migrating if needed) the database at path.
func Open(path string) (ports.Stores, error) {
	db, err := openUserDB(path)
	if err != nil {
		return ports.Stores{}, err
	}

	store := NewSQLiteStore(db)
	return ports.Stores{
		Users:       store,
		Config:      store,
		History:     store,
		Leaderboard: store,
		Daily:       store,
	}, nil
}
