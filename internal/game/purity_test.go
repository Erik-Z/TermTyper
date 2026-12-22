package game

import (
	"testing"
	"time"

	"termtyper/internal/ports"
)

// The wrappers below count every store call so the test can prove that
// rendering never reaches the stores.

type countingHistory struct {
	ports.HistoryStore
	calls *int
}

func (c countingHistory) SaveTestRecord(r *ports.TestRecord) error {
	*c.calls++
	return c.HistoryStore.SaveTestRecord(r)
}
func (c countingHistory) TestHistory(u int64, l int) ([]ports.TestRecord, error) {
	*c.calls++
	return c.HistoryStore.TestHistory(u, l)
}
func (c countingHistory) TestCount(u int64) (int, error) {
	*c.calls++
	return c.HistoryStore.TestCount(u)
}
func (c countingHistory) LifetimeStats(u int64) (ports.LifetimeStats, error) {
	*c.calls++
	return c.HistoryStore.LifetimeStats(u)
}

type countingLeaderboard struct {
	ports.LeaderboardStore
	calls *int
}

func (c countingLeaderboard) Leaderboard(t string, s time.Time, l int) ([]ports.LeaderboardEntry, error) {
	*c.calls++
	return c.LeaderboardStore.Leaderboard(t, s, l)
}
func (c countingLeaderboard) PlayerRank(t string, s time.Time, u int64) (*ports.RankedEntry, error) {
	*c.calls++
	return c.LeaderboardStore.PlayerRank(t, s, u)
}

type countingDaily struct {
	ports.DailyStore
	calls *int
}

func (c countingDaily) DailyAttempt(u int64, d int64) (*ports.DailyEntry, error) {
	*c.calls++
	return c.DailyStore.DailyAttempt(u, d)
}
func (c countingDaily) SaveDailyAttempt(e *ports.DailyEntry) error {
	*c.calls++
	return c.DailyStore.SaveDailyAttempt(e)
}
func (c countingDaily) DailyTop(d int64, l int) ([]ports.DailyEntry, error) {
	*c.calls++
	return c.DailyStore.DailyTop(d, l)
}

// TestRenderIsPure proves the invariant: a screen may load data on entry, but
// Render never touches a store.
func TestRenderIsPure(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), nil)

	var historyCalls, leaderboardCalls, dailyCalls int
	m.stores = ports.Stores{
		History: countingHistory{&fakeHistoryStore{
			records:  profileTestRecords(),
			lifetime: ports.LifetimeStats{XP: 460, Tests: 3, Duration: 120},
		}, &historyCalls},
		Leaderboard: countingLeaderboard{&fakeLeaderboardStore{
			entries: leaderboardEntries(),
			rank:    &ports.RankedEntry{Rank: 2},
		}, &leaderboardCalls},
		Daily: countingDaily{&fakeDailyStore{
			top: []ports.DailyEntry{{Name: "Erik", WPM: 88.5, Accuracy: 97}},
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
