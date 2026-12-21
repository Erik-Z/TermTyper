package cmd

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"termtyper/database"
	"termtyper/words"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func keyPress(code rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text}
}

func newTestMainMenu(t *testing.T) (*MainMenuHandler, *model) {
	t.Helper()

	m := &model{
		width:   80,
		height:  24,
		session: &Session{User: newGuestUser()},
		styles:  testStyles(),
	}
	return NewMainMenuHandler(m.session.User, m), m
}

func TestMainMenuGridNavigation(t *testing.T) {
	tests := []struct {
		name  string
		start int
		key   tea.KeyPressMsg
		want  int
	}{
		{"down moves one row", 0, keyPress(tea.KeyDown, ""), 2},
		{"j moves one row", 3, keyPress('j', "j"), 5},
		{"up moves one row", 4, keyPress(tea.KeyUp, ""), 2},
		{"k moves one row", 4, keyPress('k', "k"), 2},
		{"right moves one column", 0, keyPress(tea.KeyRight, ""), 1},
		{"l moves one column", 2, keyPress('l', "l"), 3},
		{"left moves one column", 3, keyPress(tea.KeyLeft, ""), 2},
		{"h moves one column", 1, keyPress('h', "h"), 0},
		{"up wraps to the last row", 0, keyPress(tea.KeyUp, ""), 6},
		{"k wraps to the last row", 1, keyPress('k', "k"), 6},
		{"down moves to the last row", 4, keyPress(tea.KeyDown, ""), 6},
		{"j wraps to the first row", 6, keyPress('j', "j"), 0},
		{"left wraps to the last column", 0, keyPress(tea.KeyLeft, ""), 1},
		{"h wraps to the last column", 2, keyPress('h', "h"), 3},
		{"right wraps to the first column", 1, keyPress(tea.KeyRight, ""), 0},
		{"right moves one column on the last row", 4, keyPress(tea.KeyRight, ""), 5},
		{"right wraps on the last row", 5, keyPress(tea.KeyRight, ""), 4},
		{"right on the short row stays", 6, keyPress(tea.KeyRight, ""), 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, m := newTestMainMenu(t)
			h.cursor = tt.start

			h.HandleInput(tt.key, &StateContext{model: m})

			if h.cursor != tt.want {
				t.Errorf("cursor = %d, want %d", h.cursor, tt.want)
			}
		})
	}
}

func TestMainMenuCursorStartsAtFirstItem(t *testing.T) {
	h, _ := newTestMainMenu(t)

	if h.cursor != 0 {
		t.Errorf("cursor = %d, want 0", h.cursor)
	}
	if len(h.MainMenuSelection) != 7 {
		t.Fatalf("menu has %d items, want 7", len(h.MainMenuSelection))
	}
}

func TestMainMenuEnterDispatchesEveryItem(t *testing.T) {
	tests := []struct {
		item      string
		wantState StateType
		wantType  StateHandler
	}{
		{"Timer", StateTimerTest, &TimerTestHandler{}},
		{"Word Count", StateWordCountTest, &WordCountTestHandler{}},
		{"Zen", StateZenMode, &ZenModeHandler{}},
		{"Profile", StateProfile, &ProfileHandler{}},
		{"Leaderboard", StateLeaderboard, &LeaderboardHandler{}},
		{"Daily", StateDaily, &DailyHandler{}},
		{"Race", StateRace, &RaceHandler{}},
	}

	m := &model{
		width:   80,
		height:  24,
		session: &Session{User: newGuestUser()},
		styles:  testStyles(),
	}
	user := &database.ApplicationUser{
		Id:     0,
		Config: &database.UserConfig{Time: 30, Words: 30},
	}

	for index, tt := range tests {
		t.Run(tt.item, func(t *testing.T) {
			h := &MainMenuHandler{
				BaseStateHandler:       NewBaseStateHandler(StateMainMenu),
				MainMenuSelection:      []string{"Timer", "Word Count", "Zen", "Profile", "Leaderboard", "Daily", "Race"},
				cursor:                 index,
				currentUser:            user,
				timerTestWordGenerator: words.NewGenerator(),
				wordTestWordGenerator:  words.NewGenerator(),
			}

			next, _ := h.HandleInput(keyPress(tea.KeyEnter, ""), &StateContext{model: m})

			if next == nil {
				t.Fatalf("enter on %q returned no handler", tt.item)
			}
			if got := next.GetStateType(); got != tt.wantState {
				t.Errorf("state = %d, want %d", got, tt.wantState)
			}
			if got, want := typeName(next), typeName(tt.wantType); got != want {
				t.Errorf("handler = %s, want %s", got, want)
			}
		})
	}
}

func TestMainMenuEscLogsOut(t *testing.T) {
	h, m := newTestMainMenu(t)

	next, _ := h.HandleInput(keyPress(tea.KeyEscape, ""), &StateContext{model: m})

	if next == nil {
		t.Fatal("esc returned no handler")
	}
	if _, ok := next.(*PreAuthHandler); !ok {
		t.Errorf("esc returned %s, want *PreAuthHandler", typeName(next))
	}
}

func TestMainMenuRenderFitsAndShowsEveryItem(t *testing.T) {
	h, m := newTestMainMenu(t)

	out := h.Render(m)
	lines := strings.Split(out, "\n")

	if len(lines) > m.height-2 {
		t.Errorf("height = %d lines, want at most %d", len(lines), m.height-2)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > m.width-2 {
			t.Errorf("line %d width = %d, want at most %d", i, w, m.width-2)
		}
	}

	plain := dropAnsiCodes(out)
	for _, item := range h.MainMenuSelection {
		if got := strings.Count(plain, item); got != 1 {
			t.Errorf("item %q appears %d times, want exactly once", item, got)
		}
	}
	if !strings.Contains(plain, "TermTyper - Welcome") {
		t.Error("welcome title is missing")
	}
}

func TestMainMenuColumnsAlign(t *testing.T) {
	h, m := newTestMainMenu(t)

	rows := strings.Split(dropAnsiCodes(h.Render(m)), "\n")
	var menuRows []string
	for _, row := range rows {
		if strings.Contains(row, "Timer") || strings.Contains(row, "Zen") || strings.Contains(row, "Leaderboard") {
			menuRows = append(menuRows, row)
		}
	}
	if len(menuRows) != 3 {
		t.Fatalf("found %d menu rows, want 3", len(menuRows))
	}

	wantColumn := strings.Index(menuRows[0], "Word Count")
	for i, row := range menuRows {
		var second string
		switch i {
		case 0:
			second = "Word Count"
		case 1:
			second = "Profile"
		case 2:
			second = "Daily"
		default:
			continue // the last row is short
		}
		if got := strings.Index(row, second); got != wantColumn {
			t.Errorf("row %d second column starts at %d, want %d", i, got, wantColumn)
		}
	}
}

type fakeHistoryStore struct {
	records  []database.TestRecord
	lifetime database.LifetimeStats
	err      error
	limit    int
	saved    []database.TestRecord
}

func (f *fakeHistoryStore) SaveTestRecord(record *database.TestRecord) error {
	f.saved = append(f.saved, *record)
	return nil
}

func (f *fakeHistoryStore) TestHistory(userID int64, limit int) ([]database.TestRecord, error) {
	f.limit = limit
	return f.records, f.err
}

func (f *fakeHistoryStore) TestCount(userID int64) (int, error) { return len(f.records), nil }

func (f *fakeHistoryStore) LifetimeStats(userID int64) (database.LifetimeStats, error) {
	return f.lifetime, f.err
}

func TestMainMenuShowsLevelFromLifetimeStats(t *testing.T) {
	history := &fakeHistoryStore{lifetime: database.LifetimeStats{XP: 300, Tests: 5}}
	user := &database.ApplicationUser{
		Id:       7,
		Username: "tester",
		Config:   &database.UserConfig{},
	}
	m := &model{
		width:   80,
		height:  24,
		session: &Session{User: user},
		styles:  testStyles(),
		stores:  database.Stores{History: history},
	}

	h := NewMainMenuHandler(user, m)
	h.OnEnter(&StateContext{model: m})

	if h.level != 3 {
		t.Errorf("level = %d, want 3", h.level)
	}
	if plain := dropAnsiCodes(h.Render(m)); !strings.Contains(plain, "Level 3") {
		t.Errorf("welcome line does not show the level:\n%s", plain)
	}
}

func TestMainMenuOmitsLevelWithoutHistory(t *testing.T) {
	failing := &fakeHistoryStore{err: errors.New("db is down")}

	tests := []struct {
		name    string
		user    *database.ApplicationUser
		history database.HistoryStore
	}{
		{"guest", newGuestUser(), &fakeHistoryStore{records: []database.TestRecord{{WPM: 60, Accuracy: 100}}}},
		{"no history store", &database.ApplicationUser{Id: 7, Username: "tester", Config: &database.UserConfig{}}, nil},
		{"history error", &database.ApplicationUser{Id: 7, Username: "tester", Config: &database.UserConfig{}}, failing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &model{
				width:   80,
				height:  24,
				session: &Session{User: tt.user},
				styles:  testStyles(),
				stores:  database.Stores{History: tt.history},
			}

			h := NewMainMenuHandler(tt.user, m)

			if h.level != 0 {
				t.Errorf("level = %d, want 0", h.level)
			}
			if plain := dropAnsiCodes(h.Render(m)); strings.Contains(plain, "Level") {
				t.Errorf("welcome line should not show a level:\n%s", plain)
			}
		})
	}
}

func typeName(h StateHandler) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", h), "*cmd.")
}
