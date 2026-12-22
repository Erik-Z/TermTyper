package game

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestChangePasswordRenders(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{})

	plain := dropAnsiCodes(NewChangePasswordHandler().Render(m))

	for _, want := range []string{"Change Password", "Current password", "New password", "Confirm new password", "esc: back"} {
		if !strings.Contains(plain, want) {
			t.Errorf("output missing %q:\n%s", want, plain)
		}
	}
}

func TestChangePasswordEscReturnsToProfile(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{})

	next, _ := NewChangePasswordHandler().HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next.GetStateType() != StateProfile {
		t.Errorf("esc moved to state %d, want StateProfile", next.GetStateType())
	}
}

func TestChangePasswordFitsScreen(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		m := profileTestModel(size[0], size[1], profileTestUser(), &profileFakeHistoryStore{})
		out := dropAnsiCodes(NewChangePasswordHandler().Render(m))

		lines := strings.Split(out, "\n")
		if len(lines) > m.height-2 {
			t.Errorf("%dx%d: %d lines, want <= %d", size[0], size[1], len(lines), m.height-2)
		}
		for i, line := range lines {
			if w := len([]rune(line)); w > m.width-2 {
				t.Errorf("%dx%d: line %d width %d, want <= %d: %q", size[0], size[1], i, w, m.width-2, line)
			}
		}
	}
}
