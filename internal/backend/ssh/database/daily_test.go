package database

import (
	"errors"
	"termtyper/internal/ports"
	"testing"
)

func TestSaveDailyAttemptOncePerDay(t *testing.T) {
	store := setupTestStore(t)
	user := createTestUser(t, store, "daily@test.com")
	day := int64(20000)

	entry := &ports.DailyEntry{UserID: user.Id, Day: day, WPM: 70, Accuracy: 95, XP: 66, Duration: 60, RawChars: 300, Mistakes: 2}
	if err := store.SaveDailyAttempt(entry); err != nil {
		t.Fatalf("SaveDailyAttempt failed: %v", err)
	}

	got, err := store.DailyAttempt(user.Id, day)
	if err != nil {
		t.Fatalf("DailyAttempt failed: %v", err)
	}
	if got == nil || got.WPM != 70 || got.XP != 66 {
		t.Fatalf("attempt = %+v, want the saved one", got)
	}

	history, err := store.TestHistory(user.Id, 10)
	if err != nil {
		t.Fatalf("TestHistory failed: %v", err)
	}
	if len(history) != 1 || history[0].TestType != "daily" {
		t.Errorf("history = %+v, want one daily record", history)
	}

	second := &ports.DailyEntry{UserID: user.Id, Day: day, WPM: 99, Accuracy: 99, XP: 98, Duration: 10, RawChars: 50, Mistakes: 0}
	if err := store.SaveDailyAttempt(second); !errors.Is(err, ports.ErrDailyAttemptExists) {
		t.Errorf("second attempt error = %v, want ports.ErrDailyAttemptExists", err)
	}

	lifetime, err := store.LifetimeStats(user.Id)
	if err != nil {
		t.Fatalf("ports.LifetimeStats failed: %v", err)
	}
	if lifetime.XP != 66 {
		t.Errorf("lifetime xp = %d, want 66: a rejected attempt must not add XP", lifetime.XP)
	}

	nextDay := *entry
	nextDay.Day = day + 1
	if err := store.SaveDailyAttempt(&nextDay); err != nil {
		t.Errorf("next day should be allowed: %v", err)
	}
}

func TestDailyTopRanks(t *testing.T) {
	store := setupTestStore(t)
	alice := createTestUser(t, store, "alice@test.com")
	bob := createTestUser(t, store, "bob@test.com")
	carol := createTestUser(t, store, "carol@test.com")
	day := int64(20001)

	scores := []struct {
		user     int64
		wpm, acc float64
	}{
		{alice.Id, 70, 90},
		{bob.Id, 80, 85},
		{carol.Id, 80, 95}, // same WPM as bob, better accuracy
	}
	for _, sc := range scores {
		if err := store.SaveDailyAttempt(&ports.DailyEntry{UserID: sc.user, Day: day, WPM: sc.wpm, Accuracy: sc.acc, XP: 10}); err != nil {
			t.Fatalf("SaveDailyAttempt failed: %v", err)
		}
	}

	top, err := store.DailyTop(day, 10)
	if err != nil {
		t.Fatalf("DailyTop failed: %v", err)
	}
	if len(top) != 3 {
		t.Fatalf("top = %d entries, want 3", len(top))
	}
	if top[0].UserID != carol.Id || top[1].UserID != bob.Id || top[2].UserID != alice.Id {
		t.Errorf("order = [%d %d %d], want carol, bob, alice", top[0].UserID, top[1].UserID, top[2].UserID)
	}
	if top[0].Name != "Test User" {
		t.Errorf("name = %q, want the display name", top[0].Name)
	}

	otherDay, err := store.DailyTop(day+1, 10)
	if err != nil {
		t.Fatalf("DailyTop failed: %v", err)
	}
	if len(otherDay) != 0 {
		t.Errorf("other day entries = %d, want 0", len(otherDay))
	}
}
