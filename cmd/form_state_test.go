package cmd

import (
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

func TestFormStateUpdateInitializes(t *testing.T) {
	data := &testFormData{}
	f := newFormState(data, buildTestForm)

	done, cmd := f.Update(nil)
	if done {
		t.Error("fresh form should not be done")
	}
	if cmd == nil {
		t.Error("first update should return the form init command")
	}
	if !f.initialized {
		t.Error("form should be initialized after the first update")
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
