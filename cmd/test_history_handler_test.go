package cmd

import (
	"errors"
	"strings"
	"testing"
	"time"

	"termtyper/database"

	tea "charm.land/bubbletea/v2"
)

func historyTestRecords(n int) []database.TestRecord {
	records := make([]database.TestRecord, n)
	for i := range records {
		records[i] = database.TestRecord{
			TestType:  "timer",
			WPM:       float64(100 - i),
			Accuracy:  95,
			Duration:  30,
			CreatedAt: time.Unix(int64(i), 0),
		}
	}
	return records
}

func TestTestHistoryPages(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{records: historyTestRecords(30)})
	h := NewTestHistoryHandler()
	h.OnEnter(&StateContext{model: m})
	context := &StateContext{model: m}

	first := dropAnsiCodes(h.Render(m))
	if !strings.Contains(first, "1/2") {
		t.Errorf("first page header missing:\n%s", first)
	}
	if strings.Contains(first, "75.0w") {
		t.Error("second page record leaked into the first page")
	}

	h.HandleInput(keyPress(tea.KeyRight, ""), context)

	second := dropAnsiCodes(h.Render(m))
	if !strings.Contains(second, "2/2") {
		t.Errorf("second page header missing:\n%s", second)
	}
	if !strings.Contains(second, "75.0w") {
		t.Errorf("second page record missing:\n%s", second)
	}

	// Pages clamp on render: the handler keeps counting, the screen doesn't.
	h.HandleInput(keyPress(tea.KeyRight, ""), context)
	h.Render(m)
	if h.page != 1 {
		t.Errorf("page = %d, want clamped at 1", h.page)
	}

	h.HandleInput(keyPress(tea.KeyLeft, ""), context)
	h.HandleInput(keyPress(tea.KeyLeft, ""), context)
	h.Render(m)
	if h.page != 0 {
		t.Errorf("page = %d, want clamped at 0", h.page)
	}
}

func enterHistory(m *model) *TestHistoryHandler {
	h := NewTestHistoryHandler()
	h.OnEnter(&StateContext{model: m})
	return h
}

func TestTestHistoryEscReturnsToProfile(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{})

	next, _ := NewTestHistoryHandler().HandleInput(keyPress(tea.KeyEsc, ""), &StateContext{model: m})

	if next.GetStateType() != StateProfile {
		t.Errorf("esc moved to state %d, want StateProfile", next.GetStateType())
	}
}

func TestTestHistoryGuestAndError(t *testing.T) {
	guest := profileTestModel(80, 24, newGuestUser(), nil)
	if plain := dropAnsiCodes(enterHistory(guest).Render(guest)); !strings.Contains(strings.ToLower(plain), "sign in") {
		t.Errorf("guest view should ask to sign in:\n%s", plain)
	}

	failing := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{err: errors.New("history unavailable")})
	plain := dropAnsiCodes(enterHistory(failing).Render(failing))
	if !strings.Contains(plain, "history unavailable") {
		t.Errorf("error view missing the message:\n%s", plain)
	}
}

func TestTestHistoryFullPageFitsScreen(t *testing.T) {
	records := historyTestRecords(100)

	for _, size := range [][2]int{{80, 24}, {60, 20}} {
		m := profileTestModel(size[0], size[1], profileTestUser(), &profileFakeHistoryStore{records: records})
		h := enterHistory(m)

		out := dropAnsiCodes(h.Render(m))
		lines := strings.Split(out, "\n")

		if len(lines) > m.height-2 {
			t.Errorf("%dx%d: %d lines, want <= %d", size[0], size[1], len(lines), m.height-2)
		}
		for i, line := range lines {
			if w := len([]rune(line)); w > m.width-2 {
				t.Errorf("%dx%d: line %d width %d, want <= %d", size[0], size[1], i, w, m.width-2)
			}
		}
	}
}
