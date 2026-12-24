package game

import (
	"strings"
	"testing"
	"time"

	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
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

func TestPalettePanelFitsTheFrame(t *testing.T) {
	m := paletteTestModel(profileTestUser(), &fakeConfigStore{})
	h := NewPaletteHandler(m.session.User.Config)

	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		m.width, m.height = size[0], size[1]
		out := h.panel(m)
		innerWidth, innerHeight := m.width-2, m.height-2

		lines := strings.Split(out, "\n")
		if len(lines) > innerHeight {
			t.Errorf("%dx%d: %d lines, want <= %d", size[0], size[1], len(lines), innerHeight)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w > innerWidth {
				t.Errorf("%dx%d: line %d width = %d, want <= %d", size[0], size[1], i, w, innerWidth)
			}
		}
	}
}

func TestViewThroughBloomRoot(t *testing.T) {
	m := paletteTestModel(profileTestUser(), &fakeConfigStore{})
	m.ui = bloom.New()
	m.width, m.height = 80, 24
	m.stateMachine = NewStateMachine()

	plain := dropAnsiCodes(m.View().Content)
	if !strings.Contains(plain, "a terminal typing test") {
		t.Errorf("bloom-backed view lost the screen content:\n%s", plain)
	}

	m.palette = NewPaletteHandler(m.session.User.Config)
	m.paletteAnim = anim.NewPresence(anim.Duration(0))
	if cmd := m.paletteAnim.Show(); cmd != nil {
		for i := 0; i < 5 && cmd != nil; i++ {
			cmd = anim.Update(cmd(), &m.paletteAnim)
		}
	}
	plain = dropAnsiCodes(m.View().Content)
	if !strings.Contains(plain, "search settings") {
		t.Errorf("bloom-backed view lost the palette:\n%s", plain)
	}
}

// runMsgCmds runs one command and flattens batched commands into the messages
// they produce.
func runMsgCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, c := range batch {
			msgs = append(msgs, runMsgCmds(c)...)
		}
		return msgs
	}
	return []tea.Msg{msg}
}

// stepPresence feeds the animation frames produced by cmd back through the
// model's real Update, advancing the fake clock before each frame, until want
// is true, and returns the model with the commands for the next frame. It
// fails if the presence never sends a tick.
func stepPresence(t *testing.T, m model, cmd tea.Cmd, now *time.Time, step time.Duration, want func(model) bool) (model, tea.Cmd) {
	t.Helper()
	for i := 0; i < 20; i++ {
		*now = now.Add(step)
		var next tea.Cmd
		arrived := false
		for _, msg := range runMsgCmds(cmd) {
			if _, ok := msg.(anim.FrameMsg); !ok {
				continue
			}
			arrived = true
			updated, c := m.Update(msg)
			m = updated.(model)
			next = tea.Batch(next, c)
		}
		if !arrived {
			t.Fatalf("frame %d: presence tick never arrived", i)
		}
		if want(m) {
			return m, next
		}
		cmd = next
	}
	t.Fatal("presence did not reach the wanted state")
	return m, nil
}

// TestPaletteLayerFollowsThePresence pins the layer to the presence: while
// the presence is hidden, the palette must not be drawn at all.
func TestPaletteLayerFollowsThePresence(t *testing.T) {
	m := *paletteTestModel(profileTestUser(), &fakeConfigStore{})
	m.ui = bloom.New()
	m.width, m.height = 80, 24
	m.paletteAnim = anim.NewPresence(anim.Duration(0))
	m.palette = NewPaletteHandler(m.session.User.Config)

	if plain := dropAnsiCodes(m.View().Content); strings.Contains(plain, "search settings") {
		t.Error("a hidden presence should keep the palette out of the view")
	}
}

func TestPalettePresenceFadesInAndOut(t *testing.T) {
	now := time.Unix(0, 0)
	m := *paletteTestModel(profileTestUser(), &fakeConfigStore{})
	m.ui = bloom.New()
	m.width, m.height = 80, 24
	m.stateMachine = NewStateMachine()
	m.paletteAnim = anim.NewPresence(
		anim.Duration(100*time.Millisecond),
		anim.FPS(1000),
		anim.Clock(func() time.Time { return now }),
	)

	next, cmd := m.Update(keyPress(';', ";"))
	m = next.(model)
	if m.palette == nil {
		t.Fatal("';' should open the palette")
	}
	if !m.paletteAnim.Shown() || !m.paletteAnim.Visible() {
		t.Fatalf("presence after open: shown=%v visible=%v", m.paletteAnim.Shown(), m.paletteAnim.Visible())
	}

	m, cmd = stepPresence(t, m, cmd, &now, 50*time.Millisecond, func(m model) bool {
		p := m.paletteAnim.Progress()
		return p > 0.5 && p < 1
	})
	mid := m.View().Content
	if plain := dropAnsiCodes(mid); !strings.Contains(plain, "search settings") {
		t.Errorf("mid-fade palette missing from the view:\n%s", plain)
	}

	m, cmd = stepPresence(t, m, cmd, &now, 50*time.Millisecond, func(m model) bool {
		return m.paletteAnim.Progress() >= 1
	})
	if plain := dropAnsiCodes(m.View().Content); !strings.Contains(plain, "search settings") {
		t.Errorf("faded-in palette missing from the view:\n%s", plain)
	}
	if shown := m.View().Content; shown == mid {
		t.Error("the fade should change the panel as it progresses")
	}

	next, cmd = m.Update(keyPress(tea.KeyEsc, ""))
	m = next.(model)
	if m.palette != nil {
		t.Fatal("esc should close the palette")
	}
	if m.paletteAnim.Shown() || !m.paletteAnim.Visible() {
		t.Fatalf("presence after close: shown=%v visible=%v", m.paletteAnim.Shown(), m.paletteAnim.Visible())
	}
	if m.palettePanel == "" {
		t.Fatal("the last palette frame should be kept for the fade-out")
	}
	during := m.View().Content

	m, cmd = stepPresence(t, m, cmd, &now, 50*time.Millisecond, func(m model) bool {
		return !m.paletteAnim.Visible()
	})
	if m.palettePanel != "" {
		t.Error("the kept palette frame should be cleared when the fade-out ends")
	}
	if after := m.View().Content; after == during {
		t.Error("the fade-out did not change the view")
	}
}
