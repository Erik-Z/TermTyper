package database

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"termtyper/internal/ports"
)

// SQLiteStore is the sqlite adapter for all store interfaces. It is the only
// module in the app that speaks SQL.
type SQLiteStore struct {
	db *sql.DB
}

// The adapter implements every slice of the store.
var _ ports.Store = (*SQLiteStore)(nil)

func NewSQLiteStore(db *sql.DB) *SQLiteStore {
	return &SQLiteStore{db: db}
}

func (s *SQLiteStore) CreateUser(email, password, displayName string) (*ports.ApplicationUser, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	salt, err := generateSalt()
	if err != nil {
		return nil, err
	}

	hashedPassword, err := hashPassword(password, salt)
	if err != nil {
		return nil, err
	}

	result, err := tx.Exec("INSERT INTO users (email, password, salt, display_name, created_at) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)", email, hashedPassword, salt, displayName)
	if err != nil {
		return nil, err
	}

	newUserId, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}

	newUser := &ports.ApplicationUser{
		Id:          newUserId,
		Username:    email,
		DisplayName: displayName,
	}

	defaultConfig := ports.DefaultConfig
	userConfig, err := updateConfigTx(tx, newUser.Id, defaultConfig)
	if err != nil {
		return nil, err
	}
	newUser.Config = userConfig

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return newUser, nil
}

func (s *SQLiteStore) AuthenticateUser(email, password string) (*ports.ApplicationUser, error) {
	var (
		hashedPassword string
		salt           string
		userID         int64
		displayName    string
	)
	email = strings.ToLower(strings.TrimSpace(email))

	err := s.db.QueryRow(
		"SELECT id, email, password, salt, display_name FROM users WHERE email = ?",
		email,
	).Scan(&userID, &email, &hashedPassword, &salt, &displayName)
	if err != nil {
		return nil, err
	}

	if !checkPasswordHash(password, hashedPassword, salt) {
		return nil, fmt.Errorf("invalid credentials")
	}

	userConfig, err := s.Config(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user config: %v", err)
	}

	return &ports.ApplicationUser{
		Id:          userID,
		Username:    email,
		DisplayName: displayName,
		Config:      &userConfig,
	}, nil
}

func (s *SQLiteStore) EmailExists(email string) (bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var emailFromDb string
	err := s.db.QueryRow("SELECT email FROM users WHERE email = ?", email).Scan(&emailFromDb)
	switch {
	case err == sql.ErrNoRows:
		return false, nil
	case err != nil:
		return false, fmt.Errorf("email lookup: %w", err)
	}
	return true, nil
}

func (s *SQLiteStore) UpdateDisplayName(userID int64, displayName string) error {
	_, err := s.db.Exec("UPDATE users SET display_name = ? WHERE id = ?", displayName, userID)
	return err
}

// FindOrCreateSteamUser maps a SteamID onto a local account row, creating one
// on first login. Steam accounts get an unusable random password.
func (s *SQLiteStore) FindOrCreateSteamUser(steamID uint64, name string) (*ports.ApplicationUser, error) {
	var (
		id          int64
		email       string
		displayName string
	)
	err := s.db.QueryRow("SELECT id, email, display_name FROM users WHERE steam_id = ?", steamID).Scan(&id, &email, &displayName)
	if err == nil {
		if name != "" && displayName != name {
			if err := s.UpdateDisplayName(id, name); err == nil {
				displayName = name
			}
		}
		config, err := s.Config(id)
		if err != nil {
			return nil, err
		}
		return &ports.ApplicationUser{Id: id, Username: email, DisplayName: displayName, Config: &config}, nil
	}
	if err != sql.ErrNoRows {
		return nil, err
	}

	// First Steam login: create a local row tied to the SteamID.
	salt, err := generateSalt()
	if err != nil {
		return nil, err
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	hash, err := hashPassword(base64.StdEncoding.EncodeToString(secret), salt)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	email = fmt.Sprintf("steam-%d@local", steamID)
	result, err := tx.Exec(
		"INSERT INTO users (email, password, salt, display_name, steam_id) VALUES (?, ?, ?, ?, ?)",
		email, hash, salt, name, steamID,
	)
	if err != nil {
		return nil, err
	}
	id, err = result.LastInsertId()
	if err != nil {
		return nil, err
	}

	config, err := updateConfigTx(tx, id, ports.DefaultConfig)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &ports.ApplicationUser{Id: id, Username: email, DisplayName: name, Config: config}, nil
}

func (s *SQLiteStore) ChangePassword(userID int64, currentPassword, newPassword string) error {
	var hashedPassword, salt string
	err := s.db.QueryRow("SELECT password, salt FROM users WHERE id = ?", userID).Scan(&hashedPassword, &salt)
	if err != nil {
		return err
	}
	if !checkPasswordHash(currentPassword, hashedPassword, salt) {
		return ports.ErrInvalidPassword
	}

	newSalt, err := generateSalt()
	if err != nil {
		return err
	}
	newHash, err := hashPassword(newPassword, newSalt)
	if err != nil {
		return err
	}

	_, err = s.db.Exec("UPDATE users SET password = ?, salt = ? WHERE id = ?", newHash, newSalt, userID)
	return err
}

func (s *SQLiteStore) Config(userID int64) (ports.UserConfig, error) {
	const query = `SELECT config FROM user_config WHERE user_id = ?`

	var configJSON string
	err := s.db.QueryRow(query, userID).Scan(&configJSON)
	if err != nil {
		return ports.UserConfig{}, err
	}

	var cfg ports.UserConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return ports.UserConfig{}, err
	}

	return cfg, nil
}

func (s *SQLiteStore) UpdateConfig(userID int64, cfg ports.UserConfig) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := updateConfigTx(tx, userID, cfg); err != nil {
		return err
	}

	return tx.Commit()
}

func updateConfigTx(tx *sql.Tx, userID int64, cfg ports.UserConfig) (*ports.UserConfig, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}

	finalConfig, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("config marshal failed: %w", err)
	}

	_, err = tx.Exec(
		`INSERT OR REPLACE INTO user_config
		(user_id, config) VALUES (?, ?)`,
		userID, finalConfig,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to save config: %v", err)
	}

	return &cfg, nil
}

func (s *SQLiteStore) SaveTestRecord(record *ports.TestRecord) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := saveTestTx(tx, record); err != nil {
		return err
	}

	return tx.Commit()
}

// saveTestTx records one completed test: history, lifetime counters, personal
// best and pruning, all inside the caller's transaction.
func saveTestTx(tx *sql.Tx, record *ports.TestRecord) error {
	isPunct := 0
	if record.IsPunctuation {
		isPunct = 1
	}

	_, err := tx.Exec(
		`INSERT INTO test_history
		(user_id, test_type, test_value, duration_seconds, wpm, words_typed, accuracy, isPunctuation, raw_chars, mistakes_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.UserID, record.TestType, record.TestValue, record.Duration,
		record.WPM, record.WordsTyped, record.Accuracy, isPunct,
		record.RawChars, record.MistakesCount,
	)
	if err != nil {
		return fmt.Errorf("failed to save test result: %w", err)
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
		record.UserID, record.XP, record.Duration, record.WordsTyped, record.RawChars, record.MistakesCount,
	)
	if err != nil {
		return fmt.Errorf("failed to update lifetime stats: %w", err)
	}

	_, err = tx.Exec(
		`INSERT INTO personal_bests (user_id, test_type, wpm, accuracy, achieved_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id, test_type) DO UPDATE SET
			wpm = excluded.wpm,
			accuracy = excluded.accuracy,
			achieved_at = excluded.achieved_at
		WHERE excluded.wpm > personal_bests.wpm
			OR (excluded.wpm = personal_bests.wpm AND excluded.accuracy > personal_bests.accuracy)`,
		record.UserID, record.TestType, record.WPM, record.Accuracy,
	)
	if err != nil {
		return fmt.Errorf("failed to update personal best: %w", err)
	}

	_, err = tx.Exec(
		`DELETE FROM test_history
		WHERE user_id = ? AND id NOT IN (
			SELECT id FROM test_history
			WHERE user_id = ?
			ORDER BY created_at DESC
			LIMIT ?
		)`,
		record.UserID, record.UserID, maxTestHistory,
	)
	if err != nil {
		return fmt.Errorf("failed to prune test history: %w", err)
	}

	return nil
}

func (s *SQLiteStore) TestHistory(userID int64, limit int) ([]ports.TestRecord, error) {
	rows, err := s.db.Query(
		`SELECT id, user_id, test_type, test_value, duration_seconds, wpm, words_typed,
		 accuracy, isPunctuation, raw_chars, mistakes_count, created_at
		 FROM test_history
		 WHERE user_id = ?
		 ORDER BY created_at DESC
		 LIMIT ?`,
		userID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []ports.TestRecord
	for rows.Next() {
		var r ports.TestRecord
		var isPunct int
		err := rows.Scan(
			&r.ID, &r.UserID, &r.TestType, &r.TestValue, &r.Duration,
			&r.WPM, &r.WordsTyped, &r.Accuracy, &isPunct,
			&r.RawChars, &r.MistakesCount, &r.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		r.IsPunctuation = isPunct == 1
		records = append(records, r)
	}

	return records, rows.Err()
}

func (s *SQLiteStore) TestCount(userID int64) (int, error) {
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM test_history WHERE user_id = ?", userID).Scan(&count)
	return count, err
}

func (s *SQLiteStore) AddLifetimeStats(userID int64, xp int, duration time.Duration, wordsTyped, rawChars, mistakes int) error {
	_, err := s.db.Exec(
		`INSERT INTO user_stats
		(user_id, xp, tests, duration_seconds, words_typed, raw_chars, mistakes)
		VALUES (?, ?, 0, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET
			xp = xp + excluded.xp,
			duration_seconds = duration_seconds + excluded.duration_seconds,
			words_typed = words_typed + excluded.words_typed,
			raw_chars = raw_chars + excluded.raw_chars,
			mistakes = mistakes + excluded.mistakes`,
		userID, xp, duration.Seconds(), wordsTyped, rawChars, mistakes,
	)
	if err != nil {
		return fmt.Errorf("failed to update lifetime stats: %w", err)
	}
	return nil
}

func (s *SQLiteStore) LifetimeStats(userID int64) (ports.LifetimeStats, error) {
	var l ports.LifetimeStats
	err := s.db.QueryRow(
		`SELECT xp, tests, duration_seconds, words_typed, raw_chars, mistakes
		 FROM user_stats WHERE user_id = ?`,
		userID,
	).Scan(&l.XP, &l.Tests, &l.Duration, &l.Words, &l.Chars, &l.Mistakes)
	if err == sql.ErrNoRows {
		return ports.LifetimeStats{}, nil
	}
	return l, err
}
