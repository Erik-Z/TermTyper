package database

import (
	"fmt"
	"termtyper/internal/ports"
	"testing"
	"time"
)

func saveScore(t *testing.T, store *SQLiteStore, userID int64, testType string, wpm, accuracy float64, age time.Duration) {
	t.Helper()

	record := &ports.TestRecord{
		UserID:        userID,
		TestType:      testType,
		TestValue:     30,
		Duration:      30,
		WPM:           wpm,
		WordsTyped:    100,
		Accuracy:      accuracy,
		IsPunctuation: false,
		RawChars:      500,
		MistakesCount: 0,
	}
	if err := store.SaveTestRecord(record); err != nil {
		t.Fatalf("SaveTestRecord failed: %v", err)
	}

	if age > 0 {
		if _, err := store.db.Exec(
			"UPDATE test_history SET created_at = datetime('now', ?) WHERE user_id = ? AND wpm = ?",
			fmt.Sprintf("-%d seconds", int(age.Seconds())), userID, wpm,
		); err != nil {
			t.Fatalf("failed to age record: %v", err)
		}
	}
}

func TestLeaderboardRanksBestPerUser(t *testing.T) {
	store := setupTestStore(t)
	alice := createTestUser(t, store, "alice@test.com")
	bob := createTestUser(t, store, "bob@test.com")
	carol := createTestUser(t, store, "carol@test.com")

	saveScore(t, store, alice.Id, "timer", 70, 90, 0)
	saveScore(t, store, alice.Id, "timer", 80, 85, 0) // alice's best
	saveScore(t, store, bob.Id, "timer", 80, 95, 0)   // same WPM, better accuracy
	saveScore(t, store, carol.Id, "timer", 60, 99, 0)
	saveScore(t, store, alice.Id, "words", 90, 80, 0)

	entries, err := store.Leaderboard("timer", time.Time{}, 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}

	if len(entries) != 3 {
		t.Fatalf("entries = %d, want 3 (one per user)", len(entries))
	}
	if entries[0].UserID != bob.Id || entries[1].UserID != alice.Id || entries[2].UserID != carol.Id {
		t.Errorf("order = [%d %d %d], want bob, alice, carol", entries[0].UserID, entries[1].UserID, entries[2].UserID)
	}
	if entries[0].WPM != 80 || entries[0].Accuracy != 95 {
		t.Errorf("first entry = %+v, want 80 WPM at 95%%", entries[0])
	}
	if entries[1].WPM != 80 || entries[1].Accuracy != 85 {
		t.Errorf("accuracy tiebreak failed: %+v", entries[1])
	}
}

func TestLeaderboardFiltersModeAndWindow(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "player@test.com")

	saveScore(t, store, user.Id, "timer", 70, 90, 0)
	saveScore(t, store, user.Id, "timer", 90, 90, 10*24*time.Hour) // old record, higher WPM
	saveScore(t, store, user.Id, "words", 65, 90, 0)

	week, err := store.Leaderboard("timer", time.Now().AddDate(0, 0, -7), 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}
	if len(week) != 1 || week[0].WPM != 70 {
		t.Errorf("week window = %+v, want only the recent 70 WPM test", week)
	}

	all, err := store.Leaderboard("timer", time.Time{}, 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}
	if len(all) != 1 || all[0].WPM != 90 {
		t.Errorf("all-time = %+v, want the 90 WPM best", all)
	}

	words, err := store.Leaderboard("words", time.Time{}, 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}
	if len(words) != 1 || words[0].WPM != 65 {
		t.Errorf("words mode = %+v, want the 65 WPM test", words)
	}

	zen, err := store.Leaderboard("zen", time.Time{}, 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}
	if len(zen) != 0 {
		t.Errorf("zen entries = %d, want 0", len(zen))
	}
}

func TestPlayerRank(t *testing.T) {
	store := setupTestStore(t)
	alice := createTestUser(t, store, "alice@test.com")
	bob := createTestUser(t, store, "bob@test.com")
	carol := createTestUser(t, store, "carol@test.com")

	saveScore(t, store, alice.Id, "timer", 80, 90, 0)
	saveScore(t, store, bob.Id, "timer", 90, 90, 0)
	saveScore(t, store, carol.Id, "words", 95, 90, 0) // different mode

	rank, err := store.PlayerRank("timer", time.Time{}, alice.Id)
	if err != nil {
		t.Fatalf("PlayerRank failed: %v", err)
	}
	if rank == nil || rank.Rank != 2 {
		t.Fatalf("alice rank = %+v, want rank 2", rank)
	}
	if rank.Name != "Test User" {
		t.Errorf("name = %q, want the display name", rank.Name)
	}

	noRank, err := store.PlayerRank("timer", time.Time{}, carol.Id)
	if err != nil {
		t.Fatalf("PlayerRank failed: %v", err)
	}
	if noRank != nil {
		t.Errorf("carol rank = %+v, want nil (no timer test)", noRank)
	}
}

func TestAllTimeLeaderboardSurvivesPruning(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "durable@test.com")

	saveScore(t, store, user.Id, "timer", 150, 99, 48*time.Hour) // older, so pruning drops it
	for i := 0; i < maxTestHistory+5; i++ {
		saveScore(t, store, user.Id, "timer", 40, 90, 0)
	}

	history, err := store.TestHistory(user.Id, maxTestHistory)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}
	for _, r := range history {
		if r.WPM == 150 {
			t.Fatal("the 150 WPM test should have been pruned from history")
		}
	}

	entries, err := store.Leaderboard("timer", time.Time{}, 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}
	if len(entries) != 1 || entries[0].WPM != 150 {
		t.Errorf("all-time leaderboard = %+v, want the pruned 150 WPM best", entries)
	}

	rank, err := store.PlayerRank("timer", time.Time{}, user.Id)
	if err != nil {
		t.Fatalf("PlayerRank failed: %v", err)
	}
	if rank == nil || rank.WPM != 150 {
		t.Errorf("player rank = %+v, want the pruned 150 WPM best", rank)
	}
}

func TestLeaderboardFallsBackToEmail(t *testing.T) {
	store := setupTestStore(t)
	user, err := store.CreateUser("noname@test.com", "password123", "")
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	saveScore(t, store, user.Id, "timer", 70, 90, 0)

	entries, err := store.Leaderboard("timer", time.Time{}, 10)
	if err != nil {
		t.Fatalf("Leaderboard failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name != "noname@test.com" {
		t.Errorf("entries = %+v, want the email as the name", entries)
	}
}

func TestPlayerRankTiesSharePlace(t *testing.T) {
	store := setupTestStore(t)
	alice := createTestUser(t, store, "alice@test.com")
	bob := createTestUser(t, store, "bob@test.com")

	saveScore(t, store, alice.Id, "timer", 80, 95, 0)
	saveScore(t, store, bob.Id, "timer", 80, 95, 0)

	for _, id := range []int64{alice.Id, bob.Id} {
		rank, err := store.PlayerRank("timer", time.Time{}, id)
		if err != nil {
			t.Fatalf("PlayerRank failed: %v", err)
		}
		if rank == nil || rank.Rank != 1 {
			t.Errorf("user %d rank = %+v, want shared rank 1", id, rank)
		}
	}
}
