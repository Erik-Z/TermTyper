package cmd

import (
	"testing"

	"termtyper/database"
	"termtyper/words"
)

func TestCalculateResultsReturnsNavigableHandler(t *testing.T) {
	menu := MainMenuHandler{
		currentUser: &database.ApplicationUser{
			Id:     0, // guest: persistence is skipped
			Config: &database.UserConfig{Time: 30, Words: 30},
		},
		timerTestWordGenerator: words.NewGenerator(),
		wordTestWordGenerator:  words.NewGenerator(),
	}
	m := &model{
		width:   80,
		height:  24,
		session: &Session{User: &database.ApplicationUser{Id: 0, Config: &database.UserConfig{}}},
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
