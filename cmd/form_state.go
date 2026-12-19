package cmd

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
)

const (
	minFormWidth = 10
	maxFormWidth = 80
)

type formState[T any] struct {
	form        *huh.Form
	data        *T
	build       func(*T) *huh.Form
	message     string
	messageErr  bool
	pendingInit tea.Cmd
	width       int
}

func newFormState[T any](data *T, build func(*T) *huh.Form) *formState[T] {
	f := &formState[T]{
		data:  data,
		build: build,
	}
	f.form = build(data)
	f.pendingInit = f.form.Init()
	return f
}

func (f *formState[T]) Update(msg tea.Msg) (done bool, cmd tea.Cmd) {
	var commands []tea.Cmd
	if f.pendingInit != nil {
		commands = append(commands, f.pendingInit)
		f.pendingInit = nil
	}

	updatedForm, formCmd := f.form.Update(msg)
	if form, ok := updatedForm.(*huh.Form); ok {
		f.form = form
		commands = append(commands, formCmd)
	}

	return f.form.State == huh.StateCompleted, tea.Batch(commands...)
}

// Fit sizes the form to the terminal. huh defaults to 80 columns and never
// shrinks on its own, which wraps and garbles anything narrower. Call it before
// rendering; it only does work when the width changed.
func (f *formState[T]) Fit(termWidth int) {
	if f.width == termWidth {
		return
	}
	f.width = termWidth

	width := termWidth - 2
	if width > maxFormWidth {
		width = maxFormWidth
	}
	if width < minFormWidth {
		width = minFormWidth
	}
	f.form.WithWidth(width)
}

func (f *formState[T]) Reset(message string, isError bool) tea.Cmd {
	f.message = message
	f.messageErr = isError
	f.form = f.build(f.data)
	return f.form.Init()
}

// Values returns the form data the user has entered so far.
func (f *formState[T]) Values() *T { return f.data }

// Message returns the status line to show with the form.
func (f *formState[T]) Message() (string, bool) { return f.message, f.messageErr }

func (f *formState[T]) View() string { return f.form.View() }
