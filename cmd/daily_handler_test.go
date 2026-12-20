package cmd

import (
	"strings"
	"testing"
	"time"

	"termtyper/challenge"
	"termtyper/database"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type fakeDailyStore struct {
	attempts map[int64]*database.DailyEntry
	top      []database.DailyEntry
	err      error
	saved    *database.DailyEntry
}

func (f *fakeDailyStore) DailyAttempt(userID int64, day int64) (*database.DailyEntry, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.attempts[day], nil
}

func (f *fakeDailyStore) SaveDailyAttempt(e *database.DailyEntry) error {
	if f.err != nil {
		return f.err
	}
	if f.attempts == nil {
		f.attempts = map[int64]*database.DailyEntry{}
	}
	if _, ok := f.attempts[e.Day]; ok {
		return database.ErrDailyAttemptExists
	}
	f.attempts[e.Day] = e
	f.saved = e
	return nil
}

func (f *fakeDailyStore) DailyTop(day int64, limit int) ([]database.DailyEntry, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.top, nil
}

func dailyTestModel(width, height int, user *database.ApplicationUser, store database.DailyStore) *model {
	return &model{
		width:   width,
		height:  height,
		session: &Session{User: user},
		styles:  testStyles(),
		stores:  database.Stores{Daily: store},
	}
}

func TestFormatCountdown(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{0, "00:00:00"},
		{-time.Second, "00:00:00"},
		{time.Hour + 2*time.Minute + 3*time.Second, "01:02:03"},
		{23*time.Hour + 59*time.Minute + 59*time.Second, "23:59:59"},
	}
	for _, tt := range tests {
		if got := formatCountdown(tt.in); got != tt.want {
			t.Errorf("formatCountdown(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestDailyRendersHub(t *testing.T) {
	store := &fakeDailyStore{
		top: []database.DailyEntry{{Name: "Erik", WPM: 88.5, Accuracy: 97}},
	}
	m := dailyTestModel(80, 24, profileTestUser(), store)
	h := NewDailyHandler()
	h.OnEnter(&StateContext{model: m})

	plain := dropAnsiCodes(h.Render(m))

	for _, want := range []string{"Daily Challenge", "Next challenge in", "Press enter to start", "Yesterday's top", "Erik", "88.5"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
}

func TestDailyShowsTodayAttempt(t *testing.T) {
	today := challenge.DayIndex(time.Now())
	store := &fakeDailyStore{attempts: map[int64]*database.DailyEntry{
		today: {Day: today, WPM: 72.4, Accuracy: 96, XP: 69},
	}}

	m := dailyTestModel(80, 24, profileTestUser(), store)
	h := NewDailyHandler()
	h.OnEnter(&StateContext{model: m})

	plain := dropAnsiCodes(h.Render(m))

	if !strings.Contains(plain, "You scored 72.4 WPM") || !strings.Contains(plain, "+69 XP") {
		t.Errorf("output missing the attempt:\n%s", plain)
	}
}

func TestDailyGuestCannotStart(t *testing.T) {
	m := dailyTestModel(80, 24, newGuestUser(), &fakeDailyStore{})
	h := NewDailyHandler()

	next, _ := h.HandleInput(keyPress(tea.KeyEnter, ""), &StateContext{model: m})
	if next != h {
		t.Errorf("guest enter returned %T, want the same handler", next)
	}

	plain := dropAnsiCodes(h.Render(m))
	if !strings.Contains(plain, "Sign in") {
		t.Errorf("guest view should ask to sign in:\n%s", plain)
	}
}

func TestDailyEnterStartsChallenge(t *testing.T) {
	m := dailyTestModel(80, 24, profileTestUser(), &fakeDailyStore{})

	next, _ := NewDailyHandler().HandleInput(keyPress(tea.KeyEnter, ""), &StateContext{model: m})

	challengeHandler, ok := next.(*DailyChallengeHandler)
	if !ok {
		t.Fatalf("enter returned %T, want *DailyChallengeHandler", next)
	}
	if got := string(challengeHandler.engine.Target()); got != challenge.ForDay(time.Now()) {
		t.Error("the challenge should be today's passage")
	}
}

func TestDailyEnterBlockedAfterAttempt(t *testing.T) {
	today := challenge.DayIndex(time.Now())
	m := dailyTestModel(80, 24, profileTestUser(), &fakeDailyStore{
		attempts: map[int64]*database.DailyEntry{today: {Day: today}},
	})
	h := NewDailyHandler()
	h.OnEnter(&StateContext{model: m})

	next, _ := h.HandleInput(keyPress(tea.KeyEnter, ""), &StateContext{model: m})
	if next != h {
		t.Errorf("enter after an attempt returned %T, want the same handler", next)
	}
}

func TestDailyEscReturnsToMenu(t *testing.T) {
	m := dailyTestModel(80, 24, profileTestUser(), &fakeDailyStore{})

	next, _ := NewDailyHandler().HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next.GetStateType() != StateMainMenu {
		t.Errorf("esc moved to state %d, want StateMainMenu", next.GetStateType())
	}
}

func TestDailyChallengeCompletesAndSaves(t *testing.T) {
	store := &fakeDailyStore{}
	m := dailyTestModel(80, 24, profileTestUser(), store)
	h := NewDailyChallengeHandler("hi")

	for _, r := range "hi" {
		h.HandleInput(keyPress(r, string(r)), &StateContext{model: m})
	}

	if !h.finished {
		t.Fatal("challenge should be finished after typing the passage")
	}
	if store.saved == nil {
		t.Fatal("attempt was not saved")
	}
	if store.saved.UserID != m.session.User.Id || store.saved.Day != challenge.DayIndex(time.Now()) {
		t.Errorf("saved entry = %+v", store.saved)
	}
	if store.saved.Accuracy != 100 {
		t.Errorf("accuracy = %v, want 100", store.saved.Accuracy)
	}

	plain := dropAnsiCodes(h.Render(m))
	if !strings.Contains(plain, "Daily challenge complete") || !strings.Contains(plain, "XP +") {
		t.Errorf("summary missing:\n%s", plain)
	}
}

func TestDailyChallengeSecondSaveShowsError(t *testing.T) {
	today := challenge.DayIndex(time.Now())
	store := &fakeDailyStore{attempts: map[int64]*database.DailyEntry{today: {Day: today}}}
	m := dailyTestModel(80, 24, profileTestUser(), store)
	h := NewDailyChallengeHandler("hi")

	for _, r := range "hi" {
		h.HandleInput(keyPress(r, string(r)), &StateContext{model: m})
	}

	if h.saveError == "" {
		t.Fatal("expected the duplicate attempt to be reported")
	}
	if plain := dropAnsiCodes(h.Render(m)); !strings.Contains(plain, "already attempted") {
		t.Errorf("summary missing the error:\n%s", plain)
	}
}

func TestDailyChallengeEscReturnsToDaily(t *testing.T) {
	m := dailyTestModel(80, 24, profileTestUser(), &fakeDailyStore{})

	next, _ := NewDailyChallengeHandler("hi").HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next.GetStateType() != StateDaily {
		t.Errorf("esc moved to state %d, want StateDaily", next.GetStateType())
	}
}

func TestDailyScreensFit(t *testing.T) {
	today := challenge.DayIndex(time.Now())
	store := &fakeDailyStore{
		attempts: map[int64]*database.DailyEntry{today: {Day: today, WPM: 72.4, Accuracy: 96, XP: 69}},
		top: []database.DailyEntry{
			{Name: "Erik", WPM: 88.5, Accuracy: 97},
			{Name: "a-very-long-player-name@example.com", WPM: 80, Accuracy: 95},
		},
	}

	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		m := dailyTestModel(size[0], size[1], profileTestUser(), store)

		for _, view := range []string{
			NewDailyHandler().Render(m),
			NewDailyChallengeHandler(challenge.ForDay(time.Now())).Render(m),
		} {
			plain := dropAnsiCodes(view)
			lines := strings.Split(plain, "\n")
			if len(lines) > m.height-2 {
				t.Errorf("%dx%d: %d lines, want <= %d", size[0], size[1], len(lines), m.height-2)
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w > m.width-2 {
					t.Errorf("%dx%d: line %d width %d, want <= %d", size[0], size[1], i, w, m.width-2)
				}
			}
		}
	}

	if store.attempts[today] == nil {
		t.Error("fixture lost its attempt")
	}
}
