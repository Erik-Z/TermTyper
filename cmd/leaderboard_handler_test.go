package cmd

import (
	"errors"
	"strings"
	"testing"
	"time"

	"termtyper/database"

	tea "charm.land/bubbletea/v2"
)

type fakeLeaderboardStore struct {
	entries []database.LeaderboardEntry
	rank    *database.RankedEntry
	err     error
	mode    string
	since   time.Time
	calls   int
}

func (f *fakeLeaderboardStore) Leaderboard(testType string, since time.Time, limit int) ([]database.LeaderboardEntry, error) {
	f.calls++
	f.mode = testType
	f.since = since
	if f.err != nil {
		return nil, f.err
	}
	return f.entries, nil
}

func (f *fakeLeaderboardStore) PlayerRank(testType string, since time.Time, userID int64) (*database.RankedEntry, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.rank, nil
}

func leaderboardTestModel(width, height int, user *database.ApplicationUser, store database.LeaderboardStore) *model {
	return &model{
		width:   width,
		height:  height,
		session: &Session{User: user},
		styles:  testStyles(),
		stores:  database.Stores{Leaderboard: store},
	}
}

func leaderboardEntries() []database.LeaderboardEntry {
	return []database.LeaderboardEntry{
		{UserID: 1, Name: "Erik", WPM: 92.1, Accuracy: 98},
		{UserID: 2, Name: "alice@test.com", WPM: 80, Accuracy: 95},
		{UserID: 3, Name: "bob@test.com", WPM: 64.2, Accuracy: 91},
	}
}

func TestLeaderboardRendersRanking(t *testing.T) {
	user := profileTestUser()
	store := &fakeLeaderboardStore{
		entries: leaderboardEntries(),
		rank:    &database.RankedEntry{Rank: 2, LeaderboardEntry: database.LeaderboardEntry{WPM: 80, Accuracy: 95}},
	}
	m := leaderboardTestModel(80, 24, user, store)

	plain := dropAnsiCodes(NewLeaderboardHandler().Render(m))

	for _, want := range []string{"Leaderboard", "Timer", "Today", "Erik", "alice@test.com", "92.1", "You: #2"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
	if store.mode != "timer" {
		t.Errorf("queried mode %q, want timer", store.mode)
	}
}

func TestLeaderboardNavigationSwitchesModeAndWindow(t *testing.T) {
	store := &fakeLeaderboardStore{entries: leaderboardEntries()}
	m := leaderboardTestModel(80, 24, profileTestUser(), store)
	h := NewLeaderboardHandler()
	context := &StateContext{model: m}

	firstSince := store.since

	h.HandleInput(keyPress(tea.KeyRight, ""), context)
	h.Render(m)
	if store.mode != "words" {
		t.Errorf("mode = %q after right, want words", store.mode)
	}

	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	h.Render(m)
	if !store.since.After(firstSince) {
		t.Errorf("window did not advance: %v then %v", firstSince, store.since)
	}

	h.HandleInput(keyPress(tea.KeyLeft, ""), context)
	h.Render(m)
	if store.mode != "timer" {
		t.Errorf("mode = %q after left, want timer", store.mode)
	}
}

func TestLeaderboardGuestAndUnranked(t *testing.T) {
	guest := leaderboardTestModel(80, 24, newGuestUser(), &fakeLeaderboardStore{entries: leaderboardEntries()})
	if plain := dropAnsiCodes(NewLeaderboardHandler().Render(guest)); !strings.Contains(plain, "Sign in") {
		t.Errorf("guest view should ask to sign in:\n%s", plain)
	}

	unranked := leaderboardTestModel(80, 24, profileTestUser(), &fakeLeaderboardStore{entries: leaderboardEntries()})
	if plain := dropAnsiCodes(NewLeaderboardHandler().Render(unranked)); !strings.Contains(plain, "no tests in this window") {
		t.Errorf("unranked view should say so:\n%s", plain)
	}
}

func TestLeaderboardError(t *testing.T) {
	m := leaderboardTestModel(80, 24, profileTestUser(), &fakeLeaderboardStore{err: errors.New("db is down")})
	plain := dropAnsiCodes(NewLeaderboardHandler().Render(m))

	if !strings.Contains(plain, "db is down") {
		t.Errorf("output missing the error:\n%s", plain)
	}
}

func TestLeaderboardFitsScreen(t *testing.T) {
	entries := make([]database.LeaderboardEntry, 25)
	for i := range entries {
		entries[i] = database.LeaderboardEntry{Name: "player", WPM: float64(100 - i), Accuracy: 90}
	}

	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		m := leaderboardTestModel(size[0], size[1], profileTestUser(), &fakeLeaderboardStore{entries: entries})
		out := dropAnsiCodes(NewLeaderboardHandler().Render(m))

		lines := strings.Split(out, "\n")
		if len(lines) > m.height-2 {
			t.Errorf("%dx%d: %d lines, want <= %d", size[0], size[1], len(lines), m.height-2)
		}
		for i, line := range lines {
			if w := len([]rune(line)); w > m.width-2 {
				t.Errorf("%dx%d: line %d width %d, want <= %d: %q", size[0], size[1], i, w, m.width-2, line)
			}
		}
	}
}

func TestLeaderboardEscReturnsToMainMenu(t *testing.T) {
	m := leaderboardTestModel(80, 24, profileTestUser(), &fakeLeaderboardStore{})
	next, _ := NewLeaderboardHandler().HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next.GetStateType() != StateMainMenu {
		t.Errorf("esc moved to state %d, want StateMainMenu", next.GetStateType())
	}
}
