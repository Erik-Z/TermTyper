package game

import (
	"errors"
	"strings"
	"testing"
	"time"

	"termtyper/internal/ports"

	"bloomfx.dev/bloom/anim"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// profileFakeHistoryStore is a ports.HistoryStore seeded with fixed records.
type profileFakeHistoryStore struct {
	records  []ports.TestRecord
	lifetime ports.LifetimeStats
	err      error
	calls    int
}

func (f *profileFakeHistoryStore) SaveTestRecord(record *ports.TestRecord) error { return nil }

func (f *profileFakeHistoryStore) TestHistory(userID int64, limit int) ([]ports.TestRecord, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.records, nil
}

func (f *profileFakeHistoryStore) TestCount(userID int64) (int, error) {
	return len(f.records), nil
}

func (f *profileFakeHistoryStore) LifetimeStats(userID int64) (ports.LifetimeStats, error) {
	if f.err != nil {
		return ports.LifetimeStats{}, f.err
	}
	return f.lifetime, nil
}

func (f *profileFakeHistoryStore) AddLifetimeStats(userID int64, xp int, duration time.Duration, wordsTyped, rawChars, mistakes int) error {
	return nil
}

func profileTestRecords() []ports.TestRecord {
	// Newest first, as the store returns them.
	return []ports.TestRecord{
		{TestType: "words", WPM: 80, Accuracy: 95, Duration: 30, WordsTyped: 60, RawChars: 300, MistakesCount: 5},
		{TestType: "timer", WPM: 60, Accuracy: 90, Duration: 60, WordsTyped: 40, RawChars: 200, MistakesCount: 3},
		{TestType: "zen", WPM: 70, Accuracy: 92, Duration: 45, WordsTyped: 50, RawChars: 250, MistakesCount: 2},
		{TestType: "words", WPM: 50, Accuracy: 88, Duration: 30, WordsTyped: 30, RawChars: 150, MistakesCount: 4},
	}
}

func profileTestUser() *ports.ApplicationUser {
	config := ports.DefaultConfig
	return &ports.ApplicationUser{
		Id:          7,
		Username:    "erik",
		DisplayName: "Erik",
		Config:      &config,
	}
}

func profileTestModel(width, height int, user *ports.ApplicationUser, store ports.HistoryStore) *model {
	return &model{
		width:   width,
		height:  height,
		session: &ports.Session{User: user},
		styles:  testStyles(),
		stores:  ports.Stores{History: store},
	}
}

func assertProfileFits(t *testing.T, out string, m *model) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) > m.height-2 {
		t.Errorf("rendered %d lines, want <= %d", len(lines), m.height-2)
	}
	for i, line := range lines {
		if w := lipgloss.Width(dropAnsiCodes(line)); w > m.width-2 {
			t.Errorf("line %d width = %d, want <= %d: %q", i, w, m.width-2, dropAnsiCodes(line))
		}
	}
}

func TestProfileHandlerRendersAnalytics(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{records: profileTestRecords()})

	out := enterProfile(m).Render(m)
	plain := dropAnsiCodes(out)

	for _, want := range []string{"Profile", "Erik", "Level", "XP", "WPM", "words", "timer", "zen", "Recent WPM", "esc: back"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
	assertProfileFits(t, out, m)
}

func TestProfileHandlerFitsNarrowScreen(t *testing.T) {
	m := profileTestModel(60, 20, profileTestUser(), &profileFakeHistoryStore{records: profileTestRecords()})

	out := enterProfile(m).Render(m)
	plain := dropAnsiCodes(out)

	for _, want := range []string{"Level", "WPM", "Test History", "User Settings"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
	assertProfileFits(t, out, m)
}

func TestProfileHandlerGuestAsksToSignIn(t *testing.T) {
	m := profileTestModel(80, 24, NewGuestUser(), nil)

	out := enterProfile(m).Render(m)
	plain := strings.ToLower(dropAnsiCodes(out))

	if !strings.Contains(plain, "sign in") {
		t.Errorf("guest view should ask the user to sign in:\n%s", plain)
	}
	assertProfileFits(t, out, m)
}

func TestProfileHandlerShowsHistoryError(t *testing.T) {
	store := &profileFakeHistoryStore{err: errors.New("history unavailable")}
	m := profileTestModel(80, 24, profileTestUser(), store)

	out := enterProfile(m).Render(m)
	plain := dropAnsiCodes(out)

	if !strings.Contains(plain, "history unavailable") {
		t.Errorf("output missing the history error:\n%s", plain)
	}
	if store.calls == 0 {
		t.Error("expected the handler to query the history store")
	}
	assertProfileFits(t, out, m)
}

func TestProfileHandlerEscReturnsToMainMenu(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{})

	next, _ := NewProfileHandler().HandleInput(tea.KeyPressMsg{Code: tea.KeyEsc}, &StateContext{model: m})

	if next.GetStateType() != StateMainMenu {
		t.Errorf("esc moved to state %d, want StateMainMenu", next.GetStateType())
	}
}

// enterProfile loads the screen's data like the state machine does.
func enterProfile(m *model) *ProfileHandler {
	h := NewProfileHandler()
	h.OnEnter(&StateContext{model: m})
	return h
}

func TestProfileHandlerNavigatesToPages(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{records: profileTestRecords()})
	context := &StateContext{model: m}
	h := NewProfileHandler()

	if h.cursor != 0 {
		t.Errorf("cursor = %d, want 0", h.cursor)
	}

	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	if h.cursor != 1 {
		t.Errorf("cursor = %d, want 1", h.cursor)
	}
	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	if h.cursor != 0 {
		t.Errorf("cursor = %d, want wrap to 0", h.cursor)
	}

	next, _ := h.HandleInput(keyPress(tea.KeyEnter, ""), context)
	if next.GetStateType() != StateTestHistory {
		t.Errorf("enter on Test History went to state %d", next.GetStateType())
	}

	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	next, _ = h.HandleInput(keyPress(tea.KeyEnter, ""), context)
	if next.GetStateType() != StateUserSettings {
		t.Errorf("enter on User Settings went to state %d", next.GetStateType())
	}

	h.HandleInput(keyPress(tea.KeyDown, ""), context)
	next, _ = h.HandleInput(keyPress(tea.KeyEnter, ""), context)
	if next.GetStateType() != StateChangePassword {
		t.Errorf("enter on Change Password went to state %d", next.GetStateType())
	}
}

func TestProfileXPBarShimmersWhileShown(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{records: profileTestRecords()})
	h := NewProfileHandler()

	cmd := h.OnEnter(&StateContext{model: m})
	if cmd == nil {
		t.Fatal("a profile with an XP bar should shimmer it")
	}

	fed := false
	for _, msg := range runMsgCmds(cmd) {
		if _, ok := msg.(anim.FrameMsg); !ok {
			continue
		}
		fed = true
		_, next := h.HandleInput(msg, &StateContext{model: m})
		if next == nil {
			t.Error("the shimmer should schedule its next frame")
		}
		break
	}
	if !fed {
		t.Fatal("no animation frame from the profile")
	}
	if !h.xpShimmer.Animating() {
		t.Error("the shimmer loop should be running")
	}

	out := dropAnsiCodes(h.Render(m))
	if !strings.Contains(out, "Level") {
		t.Errorf("level line missing:\n%s", out)
	}
	if !strings.ContainsAny(out, "█░") {
		t.Errorf("XP bar missing:\n%s", out)
	}
	assertProfileFits(t, out, m)
}

func TestProfileGuestHasNothingToAnimate(t *testing.T) {
	m := profileTestModel(80, 24, NewGuestUser(), nil)

	if cmd := NewProfileHandler().OnEnter(&StateContext{model: m}); cmd != nil {
		t.Error("a guest profile has no XP bar to shimmer")
	}
}

func TestProfileSparklineFlatSeries(t *testing.T) {
	got := profileSparkline([]float64{42, 42, 42})
	want := strings.Repeat(string(profileSparkBlocks[(len(profileSparkBlocks)-1)/2]), 3)

	if got != want {
		t.Errorf("flat sparkline = %q, want %q", got, want)
	}
}
