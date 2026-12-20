package cmd

import (
	"testing"
	"time"

	"termtyper/database"
)

// The wrappers below count every store call so the test can prove that
// rendering never reaches the stores.

type countingHistory struct {
	database.HistoryStore
	calls *int
}

func (c countingHistory) SaveTestRecord(r *database.TestRecord) error {
	*c.calls++
	return c.HistoryStore.SaveTestRecord(r)
}
func (c countingHistory) TestHistory(u int64, l int) ([]database.TestRecord, error) {
	*c.calls++
	return c.HistoryStore.TestHistory(u, l)
}
func (c countingHistory) TestCount(u int64) (int, error) {
	*c.calls++
	return c.HistoryStore.TestCount(u)
}
func (c countingHistory) LifetimeStats(u int64) (database.LifetimeStats, error) {
	*c.calls++
	return c.HistoryStore.LifetimeStats(u)
}

type countingLeaderboard struct {
	database.LeaderboardStore
	calls *int
}

func (c countingLeaderboard) Leaderboard(t string, s time.Time, l int) ([]database.LeaderboardEntry, error) {
	*c.calls++
	return c.LeaderboardStore.Leaderboard(t, s, l)
}
func (c countingLeaderboard) PlayerRank(t string, s time.Time, u int64) (*database.RankedEntry, error) {
	*c.calls++
	return c.LeaderboardStore.PlayerRank(t, s, u)
}

type countingDaily struct {
	database.DailyStore
	calls *int
}

func (c countingDaily) DailyAttempt(u int64, d int64) (*database.DailyEntry, error) {
	*c.calls++
	return c.DailyStore.DailyAttempt(u, d)
}
func (c countingDaily) SaveDailyAttempt(e *database.DailyEntry) error {
	*c.calls++
	return c.DailyStore.SaveDailyAttempt(e)
}
func (c countingDaily) DailyTop(d int64, l int) ([]database.DailyEntry, error) {
	*c.calls++
	return c.DailyStore.DailyTop(d, l)
}

// TestRenderIsPure proves the invariant: a screen may load data on entry, but
// Render never touches a store.
func TestRenderIsPure(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), nil)

	var historyCalls, leaderboardCalls, dailyCalls int
	m.stores = database.Stores{
		History: countingHistory{&fakeHistoryStore{
			records:  profileTestRecords(),
			lifetime: database.LifetimeStats{XP: 460, Tests: 3, Duration: 120},
		}, &historyCalls},
		Leaderboard: countingLeaderboard{&fakeLeaderboardStore{
			entries: leaderboardEntries(),
			rank:    &database.RankedEntry{Rank: 2},
		}, &leaderboardCalls},
		Daily: countingDaily{&fakeDailyStore{
			top: []database.DailyEntry{{Name: "Erik", WPM: 88.5, Accuracy: 97}},
		}, &dailyCalls},
	}

	screens := []struct {
		name string
		h    StateHandler
	}{
		{"profile", NewProfileHandler()},
		{"leaderboard", NewLeaderboardHandler()},
		{"daily", NewDailyHandler()},
		{"test history", NewTestHistoryHandler()},
		{"main menu", NewMainMenuHandler(m.session.User, m)},
	}

	for _, screen := range screens {
		t.Run(screen.name, func(t *testing.T) {
			context := &StateContext{model: m}
			if enterable, ok := screen.h.(Enterable); ok {
				if cmd := enterable.OnEnter(context); cmd != nil {
					if msg := cmd(); msg != nil {
						screen.h.HandleInput(msg, context)
					}
				}
			}

			before := historyCalls + leaderboardCalls + dailyCalls
			screen.h.Render(m)
			after := historyCalls + leaderboardCalls + dailyCalls

			if after != before {
				t.Errorf("Render touched the stores %d times", after-before)
			}
		})
	}
}
