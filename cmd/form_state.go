package cmd

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

// formState owns the lifecycle of one huh form: its model, data, status
// message, initialization and rebuild after a submit.
type formState[T any] struct {
	form        *huh.Form
	data        *T
	build       func(*T) *huh.Form
	message     string
	messageErr  bool
	initialized bool
}

func newFormState[T any](data *T, build func(*T) *huh.Form) *formState[T] {
	return &formState[T]{
		form:  build(data),
		data:  data,
		build: build,
	}
}

// Update advances the form, initializing it on the first message. done is true
// once the form has been submitted.
func (f *formState[T]) Update(msg tea.Msg) (done bool, cmd tea.Cmd) {
	var commands []tea.Cmd
	if !f.initialized {
		f.initialized = true
		commands = append(commands, f.form.Init())
	}

	updatedForm, formCmd := f.form.Update(msg)
	if form, ok := updatedForm.(*huh.Form); ok {
		f.form = form
		commands = append(commands, formCmd)
	}

	return f.form.State == huh.StateCompleted, tea.Batch(commands...)
}

// Reset rebuilds the form from the current data, shows message and returns the
// initialization command.
func (f *formState[T]) Reset(message string, isError bool) tea.Cmd {
	f.message = message
	f.messageErr = isError
	f.form = f.build(f.data)
	f.initialized = true
	return f.form.Init()
}

// Values returns the form data the user has entered so far.
func (f *formState[T]) Values() *T { return f.data }

// Message returns the status line to show with the form.
func (f *formState[T]) Message() (string, bool) { return f.message, f.messageErr }

func (f *formState[T]) View() string { return f.form.View() }
