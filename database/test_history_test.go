package database

import (
	"database/sql"
	"math"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "modernc.org/sqlite"
)

// setupTestStore opens an in-memory sqlite database migrated with the real
// migration files, so the test schema can never drift from production.
func setupTestStore(t *testing.T) *SQLiteStore {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)

	driver, err := sqlite.WithInstance(db, &sqlite.Config{
		MigrationsTable: "schema_migrations",
	})
	if err != nil {
		t.Fatalf("failed to create migration driver: %v", err)
	}

	m, err := migrate.NewWithDatabaseInstance("file://../database_migrations", "sqlite", driver)
	if err != nil {
		t.Fatalf("failed to init migrations: %v", err)
	}
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		t.Fatalf("failed to run migrations: %v", err)
	}

	return NewSQLiteStore(db)
}

func createTestUser(t *testing.T, store *SQLiteStore, email string) *ApplicationUser {
	t.Helper()

	user, err := store.CreateUser(email, "password123", "Test User")
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	return user
}

func TestSaveAndGetTestResult(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	record := &TestRecord{
		UserID:        user.Id,
		TestType:      "timer",
		TestValue:     30,
		Duration:      30.0,
		WPM:           65.5,
		WordsTyped:    327,
		Accuracy:      96.5,
		IsPunctuation: false,
		RawChars:      1635,
		MistakesCount: 12,
	}

	if err := store.SaveTestRecord(record); err != nil {
		t.Fatalf("SaveTestRecord failed: %v", err)
	}

	records, err := store.TestHistory(user.Id, 10)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}

	r := records[0]
	if r.TestType != "timer" {
		t.Errorf("expected test_type timer, got %s", r.TestType)
	}
	if r.WPM != 65.5 {
		t.Errorf("expected wpm 65.5, got %f", r.WPM)
	}
	if r.Accuracy != 96.5 {
		t.Errorf("expected accuracy 96.5, got %f", r.Accuracy)
	}
}

func TestPruneOldRecords(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	for i := 0; i < 1005; i++ {
		record := &TestRecord{
			UserID:        user.Id,
			TestType:      "timer",
			TestValue:     30,
			Duration:      30.0,
			WPM:           float64(50 + i%20),
			WordsTyped:    300,
			Accuracy:      95.0,
			IsPunctuation: false,
			RawChars:      1500,
			MistakesCount: 10,
		}
		if err := store.SaveTestRecord(record); err != nil {
			t.Fatalf("SaveTestRecord failed at iteration %d: %v", i, err)
		}
	}

	count, err := store.TestCount(user.Id)
	if err != nil {
		t.Fatalf("TestCount failed: %v", err)
	}

	if count != maxTestHistory {
		t.Errorf("expected %d records after pruning, got %d", maxTestHistory, count)
	}
}

func TestGetTestHistoryLimit(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	for i := 0; i < 50; i++ {
		record := &TestRecord{
			UserID:        user.Id,
			TestType:      "words",
			TestValue:     45,
			Duration:      45.0,
			WPM:           70.0,
			WordsTyped:    350,
			Accuracy:      98.0,
			IsPunctuation: true,
			RawChars:      1800,
			MistakesCount: 5,
		}
		if err := store.SaveTestRecord(record); err != nil {
			t.Fatalf("SaveTestRecord failed: %v", err)
		}
	}

	records, err := store.TestHistory(user.Id, 10)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}

	if len(records) != 10 {
		t.Errorf("expected 10 records with limit, got %d", len(records))
	}
}

func TestPunctuationFlag(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	record := &TestRecord{
		UserID:        user.Id,
		TestType:      "zen",
		TestValue:     0,
		Duration:      120.0,
		WPM:           80.0,
		WordsTyped:    800,
		Accuracy:      99.0,
		IsPunctuation: true,
		RawChars:      4000,
		MistakesCount: 3,
	}

	if err := store.SaveTestRecord(record); err != nil {
		t.Fatalf("SaveTestRecord failed: %v", err)
	}

	records, err := store.TestHistory(user.Id, 1)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}
	if !records[0].IsPunctuation {
		t.Error("expected punctuation to be true")
	}
}

func TestAccuracyRounding(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	record := &TestRecord{
		UserID:        user.Id,
		TestType:      "timer",
		TestValue:     60,
		Duration:      60.0,
		WPM:           55.12345,
		WordsTyped:    550,
		Accuracy:      97.12345,
		IsPunctuation: false,
		RawChars:      2750,
		MistakesCount: 15,
	}

	if err := store.SaveTestRecord(record); err != nil {
		t.Fatalf("SaveTestRecord failed: %v", err)
	}

	records, err := store.TestHistory(user.Id, 1)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}
	if math.Abs(records[0].WPM-55.12345) > 0.0001 {
		t.Errorf("expected wpm 55.12345, got %f", records[0].WPM)
	}
}

func TestGetTestCount(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	for i := 0; i < 25; i++ {
		record := &TestRecord{
			UserID:        user.Id,
			TestType:      "timer",
			TestValue:     30,
			Duration:      30.0,
			WPM:           60.0,
			WordsTyped:    300,
			Accuracy:      95.0,
			IsPunctuation: false,
			RawChars:      1500,
			MistakesCount: 10,
		}
		if err := store.SaveTestRecord(record); err != nil {
			t.Fatalf("SaveTestRecord failed: %v", err)
		}
	}

	count, err := store.TestCount(user.Id)
	if err != nil {
		t.Fatalf("TestCount failed: %v", err)
	}

	if count != 25 {
		t.Errorf("expected 25 records, got %d", count)
	}
}

func TestMultipleUsersTestHistory(t *testing.T) {
	store := setupTestStore(t)
	user1 := createTestUser(t, store, "user1@test.com")
	user2 := createTestUser(t, store, "user2@test.com")

	for i := 0; i < 10; i++ {
		if err := store.SaveTestRecord(&TestRecord{
			UserID:        user1.Id,
			TestType:      "timer",
			TestValue:     30,
			Duration:      30.0,
			WPM:           60.0,
			WordsTyped:    300,
			Accuracy:      95.0,
			IsPunctuation: false,
			RawChars:      1500,
			MistakesCount: 10,
		}); err != nil {
			t.Fatalf("SaveTestRecord failed: %v", err)
		}
		if err := store.SaveTestRecord(&TestRecord{
			UserID:        user2.Id,
			TestType:      "words",
			TestValue:     50,
			Duration:      50.0,
			WPM:           70.0,
			WordsTyped:    350,
			Accuracy:      97.0,
			IsPunctuation: true,
			RawChars:      1800,
			MistakesCount: 8,
		}); err != nil {
			t.Fatalf("SaveTestRecord failed: %v", err)
		}
	}

	user1Records, err := store.TestHistory(user1.Id, 100)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}
	user2Records, err := store.TestHistory(user2.Id, 100)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}

	if len(user1Records) != 10 {
		t.Errorf("expected 10 records for user1, got %d", len(user1Records))
	}
	if len(user2Records) != 10 {
		t.Errorf("expected 10 records for user2, got %d", len(user2Records))
	}
}

func TestLifetimeStatsSurvivePruning(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "lifetime@test.com")

	total := maxTestHistory + 5
	for i := 0; i < total; i++ {
		record := &TestRecord{
			UserID:        user.Id,
			TestType:      "timer",
			TestValue:     30,
			Duration:      30,
			WPM:           60,
			WordsTyped:    300,
			Accuracy:      90,
			IsPunctuation: false,
			RawChars:      1500,
			MistakesCount: 2,
			XP:            54,
		}
		if err := store.SaveTestRecord(record); err != nil {
			t.Fatalf("SaveTestRecord failed at %d: %v", i, err)
		}
	}

	count, err := store.TestCount(user.Id)
	if err != nil {
		t.Fatalf("TestCount failed: %v", err)
	}
	if count != maxTestHistory {
		t.Errorf("history rows = %d, want %d", count, maxTestHistory)
	}

	lifetime, err := store.LifetimeStats(user.Id)
	if err != nil {
		t.Fatalf("LifetimeStats failed: %v", err)
	}
	if lifetime.Tests != total {
		t.Errorf("lifetime tests = %d, want %d (pruning must not lose them)", lifetime.Tests, total)
	}
	if lifetime.XP != 54*total {
		t.Errorf("lifetime xp = %d, want %d", lifetime.XP, 54*total)
	}
	if lifetime.Words != 300*total || lifetime.Chars != 1500*total || lifetime.Mistakes != 2*total {
		t.Errorf("lifetime totals = %+v", lifetime)
	}
}

func TestLifetimeStatsEmptyForUnknownUser(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "fresh@test.com")

	lifetime, err := store.LifetimeStats(user.Id)
	if err != nil {
		t.Fatalf("LifetimeStats failed: %v", err)
	}
	if lifetime != (LifetimeStats{}) {
		t.Errorf("lifetime = %+v, want zero", lifetime)
	}
}

func TestTestHistoryOrdering(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "test@test.com")

	for i := 0; i < 5; i++ {
		record := &TestRecord{
			UserID:        user.Id,
			TestType:      "timer",
			TestValue:     30,
			Duration:      30.0,
			WPM:           float64(60 + i),
			WordsTyped:    300,
			Accuracy:      95.0,
			IsPunctuation: false,
			RawChars:      1500,
			MistakesCount: 10,
		}
		if err := store.SaveTestRecord(record); err != nil {
			t.Fatalf("SaveTestRecord failed: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	records, err := store.TestHistory(user.Id, 10)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}
	for i := 0; i < len(records)-1; i++ {
		if records[i].CreatedAt.Before(records[i+1].CreatedAt) {
			t.Error("records should be ordered by created_at DESC")
		}
	}
}
