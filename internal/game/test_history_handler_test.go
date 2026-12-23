package game

import (
	"errors"
	"strings"
	"testing"
	"time"

	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func historyTestRecords(n int) []ports.TestRecord {
	records := make([]ports.TestRecord, n)
	for i := range records {
		records[i] = ports.TestRecord{
			TestType:  "timer",
			WPM:       float64(100 - i),
			Accuracy:  95,
			Duration:  30,
			CreatedAt: time.Unix(int64(i), 0),
		}
	}
	return records
}

func drawHistory(m *model, h *TestHistoryHandler) string {
	return m.ui.View(m.width, m.height, h.RenderLayout(m)).Content
}

func TestTestHistoryScrollsInsteadOfPaging(t *testing.T) {
	m := profileTestModel(80, 24, profileTestUser(), &profileFakeHistoryStore{records: historyTestRecords(30)})
	m.ui = bloom.New()
	h := enterHistory(m)
	context := &StateContext{model: m}

	out := dropAnsiCodes(drawHistory(m, h))
	if !strings.Contains(out, "30 tests") {
		t.Errorf("header missing:\n%s", out)
	}
	if !strings.Contains(out, "┃") {
		t.Errorf("scrollbar thumb missing while the list is longer than the view:\n%s", out)
	}
	firstRow, lastRow := historyRow(h.records[0]), historyRow(h.records[len(h.records)-1])
	if !strings.Contains(out, firstRow) {
		t.Errorf("first record missing:\n%s", out)
	}
	if strings.Contains(out, lastRow) {
		t.Error("last record should be below the fold")
	}

	h.HandleInput(keyPress(tea.KeyEnd, ""), context)
	out = dropAnsiCodes(drawHistory(m, h))
	if !strings.Contains(out, lastRow) {
		t.Errorf("end should show the last record:\n%s", out)
	}

	h.HandleInput(keyPress(tea.KeyHome, ""), context)
	out = dropAnsiCodes(drawHistory(m, h))
	if !strings.Contains(out, firstRow) {
		t.Errorf("home should return to the first record:\n%s", out)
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
	guest := profileTestModel(80, 24, NewGuestUser(), nil)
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
