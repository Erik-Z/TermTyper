package game

import (
	"strings"
	"testing"

	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func paletteTestModel(user *ports.ApplicationUser, store ports.ConfigStore) *model {
	return &model{
		width:        80,
		height:       24,
		session:      &ports.Session{User: user},
		styles:       testStyles(),
		stores:       ports.Stores{Config: store},
		stateMachine: NewStateMachine(),
	}
}

func TestPaletteOpensWithSemicolonAndClosesWithEsc(t *testing.T) {
	m := paletteTestModel(profileTestUser(), &fakeConfigStore{})

	next, _ := m.Update(keyPress(';', ";"))
	opened := next.(model)
	if opened.palette == nil {
		t.Fatal("';' should open the palette")
	}

	next, _ = opened.Update(keyPress(tea.KeyEsc, ""))
	if next.(model).palette != nil {
		t.Error("esc should close the palette")
	}
}

func TestPaletteAllowedOnlyOnNavigationScreens(t *testing.T) {
	allowed := []StateType{StatePreAuth, StateMainMenu, StateProfile, StateLeaderboard, StateDaily, StateResults}
	for _, state := range allowed {
		if !paletteAllowed(state) {
			t.Errorf("palette should open on state %d", state)
		}
	}

	blocked := []StateType{StateTimerTest, StateWordCountTest, StateZenMode, StateLogin, StateRegister, StateUserSettings, StateChangePassword, StateDailyChallenge}
	for _, state := range blocked {
		if paletteAllowed(state) {
			t.Errorf("palette should not steal keys on state %d", state)
		}
	}
}

func TestPaletteFilters(t *testing.T) {
	cfg := ports.UserConfig{Language: "english"}
	h := NewPaletteHandler(&cfg)
	context := &StateContext{model: &model{}}

	for _, r := range "lang" {
		h.HandleInput(keyPress(r, string(r)), context)
	}

	if len(h.filtered) != len(words.Languages()) {
		t.Errorf("filtered = %d rows, want %d language rows", len(h.filtered), len(words.Languages()))
	}
	for _, row := range h.filtered {
		if row.setting.Label() != "Language" {
			t.Errorf("unexpected row %q %q", row.setting.Label(), row.value)
		}
	}
}

func TestPaletteAppliesChoice(t *testing.T) {
	cfg := ports.UserConfig{Language: "english"}
	store := &fakeConfigStore{}
	m := paletteTestModel(&ports.ApplicationUser{Id: 1, Username: "x", Config: &cfg}, store)
	h := NewPaletteHandler(&cfg)
	context := &StateContext{model: m}

	for _, r := range "1k" {
		h.HandleInput(keyPress(r, string(r)), context)
	}

	closed, _ := h.HandleInput(keyPress(tea.KeyEnter, ""), context)
	if !closed {
		t.Fatal("applying a choice should close the palette")
	}
	if m.session.User.Config.Language != "english_1k" {
		t.Errorf("language = %q, want english_1k", m.session.User.Config.Language)
	}
	if store.saved == nil || store.saved.Language != "english_1k" {
		t.Errorf("saved config = %+v, want english_1k", store.saved)
	}
}

func TestPaletteAppliesChoiceForGuestsInMemory(t *testing.T) {
	cfg := ports.UserConfig{Language: "english"}
	store := &fakeConfigStore{}
	m := paletteTestModel(&ports.ApplicationUser{Id: -1, Username: "Guest", Config: &cfg}, store)
	h := NewPaletteHandler(m.session.User.Config)
	context := &StateContext{model: m}

	for _, r := range "1k" {
		h.HandleInput(keyPress(r, string(r)), context)
	}

	closed, _ := h.HandleInput(keyPress(tea.KeyEnter, ""), context)
	if !closed {
		t.Fatal("applying a choice for a guest should still close the palette")
	}
	if m.session.User.Config.Language != "english_1k" {
		t.Errorf("language = %q, want english_1k for this session", m.session.User.Config.Language)
	}
	if store.saved != nil {
		t.Error("a guest has nothing to persist")
	}
}

func TestPaletteOverlayFillsTheFrame(t *testing.T) {
	m := paletteTestModel(profileTestUser(), &fakeConfigStore{})
	h := NewPaletteHandler(m.session.User.Config)

	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		m.width, m.height = size[0], size[1]
		base := NewMainMenuHandler(m.session.User, m).Render(m)

		out := h.Overlay(base, m)
		innerWidth, innerHeight := m.width-2, m.height-2

		lines := strings.Split(out, "\n")
		if len(lines) != innerHeight {
			t.Errorf("%dx%d: %d lines, want %d", size[0], size[1], len(lines), innerHeight)
		}
		for i, line := range lines {
			// The compositor trims blank cells; the frame pads the rest.
			if w := lipgloss.Width(line); w > innerWidth {
				t.Errorf("%dx%d: line %d width = %d, want <= %d", size[0], size[1], i, w, innerWidth)
			}
		}
	}
}
