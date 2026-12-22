package game

import (
	"fmt"
	"strings"
	"testing"

	"termtyper/internal/game/typing"
	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	"charm.land/lipgloss/v2"
	"github.com/muesli/termenv"
)

// TestEveryScreenFitsItsFrame renders each screen and checks that framing it
// produces exactly the terminal size: nothing may overflow the border.
func TestEveryScreenFitsItsFrame(t *testing.T) {
	m := &model{
		width:           80,
		height:          24,
		session:         &ports.Session{User: NewGuestUser()},
		termProfile:     termenv.ANSI256,
		foregroundColor: termenv.ANSIWhite,
		styles:          testStyles(),
	}
	m.styles = createStyles(m.termProfile, m.foregroundColor, GetThemeColor("Magenta"))
	m.session.User.Id = 1
	m.stores = ports.Stores{
		History: &fakeHistoryStore{records: []ports.TestRecord{
			{TestType: "timer", WPM: 72, Accuracy: 96, Duration: 30, WordsTyped: 50, RawChars: 250, MistakesCount: 3},
			{TestType: "words", WPM: 64, Accuracy: 92, Duration: 45, WordsTyped: 60, RawChars: 300, MistakesCount: 6},
			{TestType: "zen", WPM: 55, Accuracy: 88, Duration: 120, WordsTyped: 90, RawChars: 450, MistakesCount: 12},
		}},
		Leaderboard: &fakeLeaderboardStore{
			entries: leaderboardEntries(),
			rank:    &ports.RankedEntry{Rank: 2, LeaderboardEntry: ports.LeaderboardEntry{WPM: 80, Accuracy: 95}},
		},
		Daily: &fakeDailyStore{
			top: []ports.DailyEntry{{Name: "Erik", WPM: 88.5, Accuracy: 97}},
		},
	}

	menu := MainMenuHandler{
		currentUser:            m.session.User,
		timerTestWordGenerator: words.NewGenerator(),
		wordTestWordGenerator:  words.NewGenerator(),
	}

	results := ResultsHandler{
		BaseStateHandler: NewBaseStateHandler(StateResults),
		outcome:          typing.TestOutcome{WPM: 60, Accuracy: 95},
		wordsToEnter:     []rune("hello"),
		mainMenu:         menu,
		resultsSelection: []string{"Next Test", "Main Menu", "Replay"},
		wpmChart:         NewWPMChartBubble(40, 12),
	}

	tests := []struct {
		name string
		view func() string
	}{
		{"pre-auth", func() string { return NewPreAuthHandler().Render(m) }},
		{"login", func() string { return NewLoginHandler("").Render(m) }},
		{"register", func() string { return NewRegisterHandler("", "", "", "", "").Render(m) }},
		{"main menu", func() string { return NewMainMenuHandler(m.session.User, m).Render(m) }},
		{"timer test", func() string { return NewTimerTestHandler(menu).Render(m) }},
		{"word count test", func() string { return NewWordCountTestHandler(menu).Render(m) }},
		{"zen mode", func() string { return NewZenModeHandler(menu).Render(m) }},
		{"results", func() string { return results.Render(m) }},
		{"user settings", func() string { return NewUserSettingsHandler(m.session.User).Render(m) }},
		{"replay", func() string { return NewReplayHandler([]rune("hello"), nil, menu, "timer", nil).Render(m) }},
		{"profile", func() string { return NewProfileHandler().Render(m) }},
		{"test history", func() string { return NewTestHistoryHandler().Render(m) }},
		{"leaderboard", func() string { return NewLeaderboardHandler().Render(m) }},
		{"daily", func() string { return NewDailyHandler().Render(m) }},
		{"daily challenge", func() string {
			return NewDailyChallengeHandler("the quick brown fox jumps over the lazy dog").Render(m)
		}},
		{"change password", func() string { return NewChangePasswordHandler().Render(m) }},
		{"race", func() string {
			return NewRaceHandler(fakeMultiplayer{}, make(chan ports.RaceEvent, 1), nil, m.session.User).Render(m)
		}},
	}

	for _, size := range [][2]int{{80, 24}, {120, 40}, {60, 20}, {10, 4}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m.width, m.height = size[0], size[1]

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					m.cursor = nil
					view := tt.view()
					if m.cursor != nil {
						if m.cursor.X < 0 || m.cursor.X >= m.width-2 || m.cursor.Y < 0 || m.cursor.Y >= m.height-2 {
							t.Errorf("cursor %+v outside the inner area", m.cursor.Position)
						}
					}
					framed := frame(view, m.width, m.height, m.styles)
					lines := strings.Split(framed, "\n")

					if len(lines) != m.height {
						t.Errorf("height = %d lines, want %d", len(lines), m.height)
					}
					for i, line := range lines {
						if w := lipgloss.Width(line); w != m.width {
							t.Errorf("line %d width = %d, want %d: %q", i, w, m.width, dropAnsiCodes(line))
						}
					}
					if !strings.Contains(dropAnsiCodes(framed), "╔") {
						t.Error("missing border")
					}
				})
			}
		})
	}
}
