package game

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"termtyper/internal/game/words"
	"termtyper/internal/ports"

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
		session: &ports.Session{User: NewGuestUser()},
		styles:  testStyles(),
	}
	return NewMainMenuHandler(m.session.User, m), m
}

func TestMainMenuListNavigation(t *testing.T) {
	tests := []struct {
		name  string
		start int
		key   tea.KeyPressMsg
		want  int
	}{
		{"down moves one item", 0, keyPress(tea.KeyDown, ""), 1},
		{"j moves one item", 2, keyPress('j', "j"), 3},
		{"up moves one item", 4, keyPress(tea.KeyUp, ""), 3},
		{"k moves one item", 4, keyPress('k', "k"), 3},
		{"up wraps to last item", 0, keyPress(tea.KeyUp, ""), 6},
		{"k wraps to last item", 0, keyPress('k', "k"), 6},
		{"down wraps to first item", 6, keyPress(tea.KeyDown, ""), 0},
		{"j wraps to first item", 6, keyPress('j', "j"), 0},
		{"end jumps to last item", 1, keyPress(tea.KeyEnd, ""), 6},
		{"home jumps to first item", 5, keyPress(tea.KeyHome, ""), 0},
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

func TestMainMenuEnterAndNumberKeysDispatchEveryItem(t *testing.T) {
	tests := []struct {
		item      string
		wantState StateType
		wantType  StateHandler
	}{
		{"Timer", StateTimerTest, &TimerTestHandler{}},
		{"Word Count", StateWordCountTest, &WordCountTestHandler{}},
		{"Zen", StateZenMode, &ZenModeHandler{}},
		{"Daily", StateDaily, &DailyHandler{}},
		{"Race", StateRace, &RaceHandler{}},
		{"Profile", StateProfile, &ProfileHandler{}},
		{"Leaderboard", StateLeaderboard, &LeaderboardHandler{}},
	}

	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: NewGuestUser()},
		styles:  testStyles(),
	}
	user := &ports.ApplicationUser{
		Id:     0,
		Config: &ports.UserConfig{Time: 30, Words: 30},
	}

	for index, tt := range tests {
		t.Run(tt.item, func(t *testing.T) {
			h := &MainMenuHandler{
				BaseStateHandler:       NewBaseStateHandler(StateMainMenu),
				MainMenuSelection:      append([]string(nil), defaultMainMenuItems...),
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
				t.Errorf("enter state = %d, want %d", got, tt.wantState)
			}
			if got, want := typeName(next), typeName(tt.wantType); got != want {
				t.Errorf("enter handler = %s, want %s", got, want)
			}

			// Numeric jump 1..7 opens the item from any cursor position.
			h.cursor = 0
			digit := rune('1' + index)
			jumped, _ := h.HandleInput(keyPress(digit, string(digit)), &StateContext{model: m})
			if jumped == nil || jumped.GetStateType() != tt.wantState {
				t.Errorf("key %q state = %v, want %d", string(digit), jumped, tt.wantState)
			}
		})
	}
}

func TestMainMenuClickSelectsThenOpens(t *testing.T) {
	h, m := newTestMainMenu(t)
	ctx := &StateContext{model: m}

	next, _ := h.HandleInput(mainMenuClickMsg{index: 4}, ctx)
	if next != h || h.cursor != 4 {
		t.Fatalf("first click should select index 4; cursor=%d handler=%T", h.cursor, next)
	}

	opened, _ := h.HandleInput(mainMenuClickMsg{index: 4}, ctx)
	if opened == nil || opened.GetStateType() != StateRace {
		t.Fatalf("second click on selected item should open Race, got %T", opened)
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

	for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 20}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m.width, m.height = size[0], size[1]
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
					t.Errorf("item %q appears %d times, want exactly once:\n%s", item, got, plain)
				}
			}
			if !strings.Contains(plain, "TermTyper") {
				t.Error("brand header is missing")
			}
			if !strings.Contains(plain, "Guest") {
				t.Error("player identity is missing")
			}

			// Wide and standard views show the right-hand detail pane; the
			// 60-column floor folds it away cleanly.
			hasDetail := strings.Contains(plain, "Timed Sprint")
			wantDetail := (size[0] - 2) >= mainMenuSplitMinW
			if hasDetail != wantDetail {
				t.Errorf("detail pane shown = %v, want %v:\n%s", hasDetail, wantDetail, plain)
			}

			if wantDetail {
				for idx := range h.MainMenuSelection {
					h.cursor = idx
					card := dropAnsiCodes(h.Render(m))
					if strings.Contains(card, "…") {
						t.Errorf("cursor %d (%s) truncated at %dx%d:\n%s", idx, h.MainMenuSelection[idx], size[0], size[1], card)
					}
				}
				h.cursor = 0
			}
		})
	}
}

func TestMainMenuDetailFollowsCursorAndShowsStats(t *testing.T) {
	history := &fakeHistoryStore{
		records: []ports.TestRecord{
			{TestType: "timer", WPM: 84.2, Accuracy: 96, Duration: 30},
			{TestType: "words", WPM: 91.0, Accuracy: 98, Duration: 25},
		},
		lifetime: ports.LifetimeStats{XP: 340, Tests: 2, Duration: 55},
	}
	user := profileTestUser()
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: user},
		styles:  testStyles(),
		stores:  ports.Stores{History: history},
	}

	h := NewMainMenuHandler(user, m)
	h.OnEnter(&StateContext{model: m})

	plain := dropAnsiCodes(h.Render(m))
	for _, want := range []string{"Timed Sprint", "84.2 best", "1 test"} {
		if !strings.Contains(plain, want) {
			t.Errorf("Timer preview missing %q:\n%s", want, plain)
		}
	}

	// Move to Profile (index 5) and verify the analytics summary updates.
	h.cursor = 5
	plain = dropAnsiCodes(h.Render(m))
	for _, want := range []string{"Player Analytics", "Level 3", "91.0 best"} {
		if !strings.Contains(plain, want) {
			t.Errorf("Profile preview missing %q:\n%s", want, plain)
		}
	}
}

type fakeHistoryStore struct {
	records  []ports.TestRecord
	lifetime ports.LifetimeStats
	err      error
	limit    int
	saved    []ports.TestRecord
}

func (f *fakeHistoryStore) SaveTestRecord(record *ports.TestRecord) error {
	f.saved = append(f.saved, *record)
	return nil
}

func (f *fakeHistoryStore) TestHistory(userID int64, limit int) ([]ports.TestRecord, error) {
	f.limit = limit
	return f.records, f.err
}

func (f *fakeHistoryStore) TestCount(userID int64) (int, error) { return len(f.records), nil }

func (f *fakeHistoryStore) LifetimeStats(userID int64) (ports.LifetimeStats, error) {
	return f.lifetime, f.err
}

func (f *fakeHistoryStore) AddLifetimeStats(userID int64, xp int, duration time.Duration, wordsTyped, rawChars, mistakes int) error {
	return nil
}

func TestMainMenuShowsLevelFromLifetimeStats(t *testing.T) {
	history := &fakeHistoryStore{lifetime: ports.LifetimeStats{XP: 300, Tests: 5}}
	user := &ports.ApplicationUser{
		Id:       7,
		Username: "tester",
		Config:   &ports.UserConfig{},
	}
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: user},
		styles:  testStyles(),
		stores:  ports.Stores{History: history},
	}

	h := NewMainMenuHandler(user, m)
	h.OnEnter(&StateContext{model: m})

	if h.level != 3 {
		t.Errorf("level = %d, want 3", h.level)
	}
	if plain := dropAnsiCodes(h.Render(m)); !strings.Contains(plain, "Level 3") {
		t.Errorf("header does not show the level:\n%s", plain)
	}
}

func TestMainMenuOmitsLevelWithoutHistory(t *testing.T) {
	failing := &fakeHistoryStore{err: errors.New("db is down")}

	tests := []struct {
		name    string
		user    *ports.ApplicationUser
		history ports.HistoryStore
	}{
		{"guest", NewGuestUser(), &fakeHistoryStore{records: []ports.TestRecord{{WPM: 60, Accuracy: 100}}}},
		{"no history store", &ports.ApplicationUser{Id: 7, Username: "tester", Config: &ports.UserConfig{}}, nil},
		{"history error", &ports.ApplicationUser{Id: 7, Username: "tester", Config: &ports.UserConfig{}}, failing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &model{
				width:   80,
				height:  24,
				session: &ports.Session{User: tt.user},
				styles:  testStyles(),
				stores:  ports.Stores{History: tt.history},
			}

			h := NewMainMenuHandler(tt.user, m)
			h.OnEnter(&StateContext{model: m})

			if h.level != 0 {
				t.Errorf("level = %d, want 0", h.level)
			}
			if plain := dropAnsiCodes(h.Render(m)); strings.Contains(plain, "Level") {
				t.Errorf("menu should not show a level:\n%s", plain)
			}
		})
	}
}

func typeName(h StateHandler) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", h), "*cmd.")
}
