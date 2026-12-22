package game

import (
	"strings"
	"testing"

	"charm.land/huh/v2"
)

type testFormData struct {
	name string
}

func buildTestForm(d *testFormData) *huh.Form {
	return huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Name").Value(&d.name),
		),
	)
}

func TestFormStateViewBeforeUpdate(t *testing.T) {
	f := newFormState(&testFormData{name: "hello"}, buildTestForm)

	if f.View() == "" {
		t.Error("form should render before the first update")
	}
}

func TestFormStateReturnsInitOnFirstUpdate(t *testing.T) {
	f := newFormState(&testFormData{}, buildTestForm)

	if f.pendingInit == nil {
		t.Fatal("form should be initialized on construction")
	}

	done, _ := f.Update(nil)
	if done {
		t.Error("fresh form should not be done")
	}
	if f.pendingInit != nil {
		t.Error("init command should be handed back exactly once")
	}
}

func TestFormStateResizesToTerminal(t *testing.T) {
	tests := []struct {
		name      string
		termWidth int
		wantMax   int
	}{
		{"narrow terminal", 40, 38},
		{"wide terminal caps at the content width", 200, maxFormWidth},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFormState(&testFormData{}, buildTestForm)
			f.Fit(tt.termWidth)

			maxLine := 0
			for _, line := range strings.Split(f.View(), "\n") {
				if w := len([]rune(dropAnsiCodes(line))); w > maxLine {
					maxLine = w
				}
			}
			if maxLine > tt.wantMax {
				t.Errorf("widest form line = %d, want <= %d", maxLine, tt.wantMax)
			}
		})
	}
}

func TestFormStateResetKeepsTheFittedWidth(t *testing.T) {
	f := newFormState(&testFormData{}, buildTestForm)
	f.Fit(120)

	f.Reset("❌ nope", true)

	widest := 0
	for _, line := range strings.Split(f.View(), "\n") {
		if w := len([]rune(dropAnsiCodes(line))); w > widest {
			widest = w
		}
	}
	if widest > maxFormWidth {
		t.Errorf("form is %d wide after reset, want <= %d", widest, maxFormWidth)
	}
}

func TestFormStateResetRebuildsFromData(t *testing.T) {
	data := &testFormData{name: "typed"}
	f := newFormState(data, buildTestForm)

	cmd := f.Reset("❌ nope", true)
	if cmd == nil {
		t.Error("Reset should return the init command")
	}

	message, isError := f.Message()
	if message != "❌ nope" || !isError {
		t.Errorf("message = (%q, %v), want (%q, true)", message, isError, "❌ nope")
	}
	if got := f.Values().name; got != "typed" {
		t.Errorf("data lost on reset: %q", got)
	}
}
