package game

import (
	"strings"
	"testing"

	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	"charm.land/lipgloss/v2"
)

func TestCalculateResultsReturnsNavigableHandler(t *testing.T) {
	menu := MainMenuHandler{
		currentUser: &ports.ApplicationUser{
			Id:     0, // guest: persistence is skipped
			Config: &ports.UserConfig{Time: 30, Words: 30},
		},
		timerTestWordGenerator: words.NewGenerator(),
		wordTestWordGenerator:  words.NewGenerator(),
	}
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: &ports.ApplicationUser{Id: 0, Config: &ports.UserConfig{}}},
	}
	context := &StateContext{model: m}

	timerHandler := NewTimerTestHandler(menu)
	if got := timerHandler.calculateResults(m, context).GetStateType(); got != StateResults {
		t.Errorf("timer results state = %d, want StateResults", got)
	}

	wordCountHandler := NewWordCountTestHandler(menu)
	if got := wordCountHandler.calculateResults(m, context).GetStateType(); got != StateResults {
		t.Errorf("word count results state = %d, want StateResults", got)
	}
}

func TestResultsFillWidthAndShowXP(t *testing.T) {
	menu := MainMenuHandler{
		currentUser: &ports.ApplicationUser{
			Id:     0, // guest: persistence is skipped
			Config: &ports.UserConfig{Time: 30, Words: 30},
		},
		timerTestWordGenerator: words.NewGenerator(),
		wordTestWordGenerator:  words.NewGenerator(),
	}
	m := &model{
		width:   80,
		height:  24,
		session: &ports.Session{User: &ports.ApplicationUser{Id: 0, Config: &ports.UserConfig{}}},
		styles:  testStyles(),
	}
	context := &StateContext{model: m}

	h := NewTimerTestHandler(menu)
	for i := 0; i < 60; i++ {
		h.engine.Apply('a', 0)
	}

	results := h.calculateResults(m, context)

	if results.wpmChart.width != m.width/2 {
		t.Errorf("chart width = %d, want %d", results.wpmChart.width, m.width/2)
	}

	plain := dropAnsiCodes(results.Render(m))
	if !strings.Contains(plain, "XP: +") {
		t.Errorf("results missing the XP gained:\n%s", plain)
	}

	framed := frame(results.Render(m), m.width, m.height, m.styles)
	lines := strings.Split(framed, "\n")
	if len(lines) != m.height {
		t.Errorf("framed results height = %d, want %d", len(lines), m.height)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != m.width {
			t.Errorf("framed line %d width = %d, want %d", i, w, m.width)
		}
	}
}
