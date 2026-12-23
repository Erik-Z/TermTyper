package game

import (
	"strings"
	"testing"

	"termtyper/internal/game/typing"
	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func typingTestModel(width, height int) *model {
	return &model{
		width:   width,
		height:  height,
		session: &ports.Session{User: NewGuestUser()},
		styles:  testStyles(),
		ui:      bloom.New(),
	}
}

func TestViewRendersEveryLayoutHandler(t *testing.T) {
	m := *typingTestModel(80, 24)
	m.stateMachine = NewStateMachine()
	menu := MainMenuHandler{
		currentUser:            m.session.User,
		timerTestWordGenerator: words.NewGenerator(),
		wordTestWordGenerator:  words.NewGenerator(),
	}

	daily := NewDailyChallengeHandler("the quick brown fox")
	daily.finished = true
	race := NewRaceHandler(fakeMultiplayer{}, make(chan ports.RaceEvent, 1), nil, m.session.User)
	race.phase = raceTyping
	race.engine = typing.New([]rune("hello world"))

	cases := []struct {
		name    string
		state   StateType
		handler StateHandler
	}{
		{"timer", StateTimerTest, NewTimerTestHandler(menu)},
		{"words", StateWordCountTest, NewWordCountTestHandler(menu)},
		{"zen", StateZenMode, NewZenModeHandler(menu)},
		{"replay", StateReplay, NewReplayHandler([]rune("hello"), nil, menu, "timer", nil)},
		{"daily finished", StateDailyChallenge, daily},
		{"race menu", StateRace, NewRaceHandler(fakeMultiplayer{}, make(chan ports.RaceEvent, 1), nil, m.session.User)},
		{"race typing", StateRace, race},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			m.stateMachine.currentState = tt.state
			m.stateMachine.handlers[tt.state] = tt.handler
			next, _ := m.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
			m = next.(model)
			if v := m.View(); dropAnsiCodes(v.Content) == "" {
				t.Error("empty view")
			}
		})
	}
}

func TestViewPlacesCursorForTypingScreen(t *testing.T) {
	m := *typingTestModel(80, 24)
	m.stateMachine = NewStateMachine()
	menu := MainMenuHandler{
		currentUser:            m.session.User,
		timerTestWordGenerator: words.NewGenerator(),
	}
	h := NewTimerTestHandler(menu)
	m.stateMachine.currentState = StateTimerTest
	m.stateMachine.handlers[StateTimerTest] = h

	next, _ := m.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	m = next.(model)
	first := m.View()
	if first.Cursor == nil {
		t.Fatal("bloom-backed typing view has no terminal cursor")
	}

	target := h.engine.Target()
	if len(target) < 2 {
		t.Fatal("generator gave a target too short to type")
	}
	next, _ = m.Update(keyPress(target[0], string(target[0])))
	m = next.(model)
	typed := m.View()
	if typed.Cursor == nil {
		t.Fatal("no cursor after typing")
	}
	if *typed.Cursor == *first.Cursor {
		t.Errorf("cursor did not move after typing: %+v", *first.Cursor)
	}

	lines := strings.Split(dropAnsiCodes(typed.Content), "\n")
	if typed.Cursor.Y < 0 || typed.Cursor.Y >= len(lines) {
		t.Fatalf("cursor row %d outside %d lines", typed.Cursor.Y, len(lines))
	}
	line := []rune(lines[typed.Cursor.Y])
	if typed.Cursor.X < 0 || typed.Cursor.X >= len(line) {
		t.Fatalf("cursor column %d outside a line of %d", typed.Cursor.X, len(line))
	}
	if got := line[typed.Cursor.X]; got != target[1] {
		t.Errorf("cursor cell = %q, want the next target character %q", got, target[1])
	}
}

// drawTyping renders the typing screen through the bloom root, as View does,
// and returns the view with the terminal cursor placed from the layout.
func drawTyping(m *model, screen *typingLayout, header, footer string) tea.View {
	return m.ui.View(m.width, m.height, frameLayout(screen.content(m, header, footer), m.width, m.height, m.styles))
}

func TestTypingLayoutShowsHeaderFooterAndTarget(t *testing.T) {
	m := typingTestModel(80, 24)
	engine := typing.New([]rune("hello world"))
	engine.Apply('h', 0)
	engine.Apply('e', 0)

	var screen typingLayout
	screen.sync(m, engine)

	plain := dropAnsiCodes(screen.render(m, "HEADER", "FOOTER"))
	for _, want := range []string{"HEADER", "FOOTER", "hello world"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}

	if plain := dropAnsiCodes(screen.render(m, "HEADER", "")); strings.Contains(plain, "FOOTER") {
		t.Error("unexpected footer")
	}

	zen := typing.NewZen()
	zen.Apply('a', 0)
	zen.Apply('b', 0)
	screen.sync(m, zen)
	if plain := dropAnsiCodes(screen.render(m, "ZEN", "")); !strings.Contains(plain, "ZEN") || !strings.Contains(plain, "ab") {
		t.Errorf("zen output missing content:\n%s", plain)
	}
}

func TestTypingLayoutCentersOnTheParagraph(t *testing.T) {
	m := typingTestModel(80, 24)
	engine := typing.New([]rune("hi"))
	var screen typingLayout
	screen.sync(m, engine)

	lines := strings.Split(dropAnsiCodes(screen.render(m, "HEADER", "")), "\n")
	for _, line := range lines {
		if !strings.Contains(line, "HEADER") {
			continue
		}
		lead := len(line) - len(strings.TrimLeft(line, " "))
		want := (m.width - 2 - screen.width(m)) / 2
		if diff := lead - want; diff < -1 || diff > 1 {
			t.Errorf("header starts at column %d, want about %d", lead, want)
		}
		return
	}
	t.Fatal("header not drawn")
}

func TestTypingLayoutCursorTracksEveryPosition(t *testing.T) {
	target := []rune("alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima")
	m := typingTestModel(40, 20) // narrow on purpose: the paragraph wraps
	engine := typing.New(target)
	var screen typingLayout

	for k := 0; k < len(target); k++ {
		if k > 0 {
			engine.Apply(target[k-1], 0)
		}
		screen.sync(m, engine)
		v := drawTyping(m, &screen, "", "")
		if v.Cursor == nil {
			t.Fatalf("k=%d: no cursor", k)
		}

		lines := strings.Split(dropAnsiCodes(v.Content), "\n")
		if v.Cursor.Y < 0 || v.Cursor.Y >= len(lines) {
			t.Fatalf("k=%d: cursor row %d outside %d lines", k, v.Cursor.Y, len(lines))
		}
		line := []rune(lines[v.Cursor.Y])
		if v.Cursor.X < 0 || v.Cursor.X >= len(line) {
			t.Fatalf("k=%d: cursor column %d outside a line of %d", k, v.Cursor.X, len(line))
		}

		if got, want := line[v.Cursor.X], target[k]; got != want {
			t.Fatalf("k=%d: cursor cell = %q, want %q\nline: %q", k, got, want, string(line))
		}
	}
}

func TestTypingLayoutZenCursorAtEveryPrefix(t *testing.T) {
	input := []rune("the quick brown fox jumps over the lazy dog and keeps going until the line wraps nicely somewhere")
	m := typingTestModel(60, 20)

	for k := 1; k <= len(input); k++ {
		engine := typing.NewZen()
		for _, r := range input[:k] {
			engine.Apply(r, 0)
		}

		var screen typingLayout
		screen.sync(m, engine)
		v := drawTyping(m, &screen, "H", "F")
		if v.Cursor == nil {
			t.Fatalf("k=%d: no cursor", k)
		}
		lines := strings.Split(dropAnsiCodes(v.Content), "\n")

		// The cell just before the cursor must hold the last typed character.
		got := rune(0)
		if v.Cursor.X > 0 {
			got = []rune(lines[v.Cursor.Y])[v.Cursor.X-1]
		} else if v.Cursor.Y > 0 {
			prev := []rune(lines[v.Cursor.Y-1])
			got = prev[len(prev)-1]
		}
		if want := input[k-1]; got != want {
			t.Fatalf("k=%d: cell before cursor = %q, want %q (X=%d Y=%d)\n%s", k, got, want, v.Cursor.X, v.Cursor.Y, strings.Join(lines, "\n"))
		}
	}
}

func TestTypingLayoutKeepsCaretInSight(t *testing.T) {
	target := []rune(strings.Repeat("word ", 60))
	m := typingTestModel(30, 16)
	engine := typing.New(target)
	var screen typingLayout

	for k := 0; k < len(target); k++ {
		if k > 0 {
			engine.Apply(target[k-1], 0)
		}
		screen.sync(m, engine)
		drawTyping(m, &screen, "", "")

		view, ok := m.ui.Frame().Viewport(typingViewportID)
		if !ok {
			t.Fatalf("k=%d: viewport not in the frame", k)
		}
		cell, in := view.CaretCell(screen.sel)
		if !in {
			t.Fatalf("k=%d: caret at %v outside the %dx%d viewport", k, cell, view.Width, view.Rows)
		}
	}
}
