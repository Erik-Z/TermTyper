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

// enterLeaderboard loads the board and applies the async result, like the
// state machine does.
func enterLeaderboard(t *testing.T, h *LeaderboardHandler, m *model) {
	t.Helper()
	context := &StateContext{model: m}
	if cmd := h.OnEnter(context); cmd != nil {
		h.HandleInput(cmd(), context)
	}
}

// pressLeaderboard sends one key and applies any resulting load.
func pressLeaderboard(t *testing.T, h *LeaderboardHandler, m *model, key tea.KeyPressMsg) {
	t.Helper()
	context := &StateContext{model: m}
	_, cmd := h.HandleInput(key, context)
	if cmd != nil {
		h.HandleInput(cmd(), context)
	}
}

func TestLeaderboardRendersRanking(t *testing.T) {
	user := profileTestUser()
	store := &fakeLeaderboardStore{
		entries: leaderboardEntries(),
		rank:    &database.RankedEntry{Rank: 2, LeaderboardEntry: database.LeaderboardEntry{WPM: 80, Accuracy: 95}},
	}
	m := leaderboardTestModel(80, 24, user, store)
	h := NewLeaderboardHandler()
	enterLeaderboard(t, h, m)

	plain := dropAnsiCodes(h.Render(m))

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
	enterLeaderboard(t, h, m)

	firstSince := store.since

	pressLeaderboard(t, h, m, keyPress(tea.KeyRight, ""))
	if store.mode != "words" {
		t.Errorf("mode = %q after right, want words", store.mode)
	}

	pressLeaderboard(t, h, m, keyPress(tea.KeyDown, ""))
	if store.since.Equal(firstSince) {
		t.Errorf("window did not change: still %v", store.since)
	}

	pressLeaderboard(t, h, m, keyPress(tea.KeyLeft, ""))
	if store.mode != "timer" {
		t.Errorf("mode = %q after left, want timer", store.mode)
	}
}

func TestLeaderboardGuestAndUnranked(t *testing.T) {
	guest := leaderboardTestModel(80, 24, newGuestUser(), &fakeLeaderboardStore{entries: leaderboardEntries()})
	guestHandler := NewLeaderboardHandler()
	enterLeaderboard(t, guestHandler, guest)
	if plain := dropAnsiCodes(guestHandler.Render(guest)); !strings.Contains(plain, "Sign in") {
		t.Errorf("guest view should ask to sign in:\n%s", plain)
	}

	unranked := leaderboardTestModel(80, 24, profileTestUser(), &fakeLeaderboardStore{entries: leaderboardEntries()})
	unrankedHandler := NewLeaderboardHandler()
	enterLeaderboard(t, unrankedHandler, unranked)
	if plain := dropAnsiCodes(unrankedHandler.Render(unranked)); !strings.Contains(plain, "no tests in this window") {
		t.Errorf("unranked view should say so:\n%s", plain)
	}
}

func TestLeaderboardError(t *testing.T) {
	m := leaderboardTestModel(80, 24, profileTestUser(), &fakeLeaderboardStore{err: errors.New("db is down")})
	h := NewLeaderboardHandler()
	enterLeaderboard(t, h, m)

	plain := dropAnsiCodes(h.Render(m))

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
		h := NewLeaderboardHandler()
		enterLeaderboard(t, h, m)
		out := dropAnsiCodes(h.Render(m))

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
