package game

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

// ChangePasswordHandler lets a signed-in user replace their password.
type ChangePasswordHandler struct {
	*BaseStateHandler
	form *formState[ChangePasswordFormData]
}

type ChangePasswordFormData struct {
	current  string
	password string
	confirm  string
}

func NewChangePasswordHandler() *ChangePasswordHandler {
	data := &ChangePasswordFormData{}

	handler := &ChangePasswordHandler{
		BaseStateHandler: NewBaseStateHandler(StateChangePassword),
	}
	handler.form = newFormState(data, func(d *ChangePasswordFormData) *huh.Form {
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Current password").
					Value(&d.current).
					EchoMode(huh.EchoModePassword),
				huh.NewInput().
					Title("New password (min 8 chars)").
					Value(&d.password).
					EchoMode(huh.EchoModePassword).
					Validate(func(str string) error {
						if len(str) < 8 {
							return fmt.Errorf("password must be at least 8 characters")
						}
						return nil
					}),
				huh.NewInput().
					Title("Confirm new password").
					Value(&d.confirm).
					EchoMode(huh.EchoModePassword),
			),
		)
	})

	return handler
}

func (h *ChangePasswordHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return NewProfileHandler(), nil
	}

	done, cmd := h.form.Update(msg)
	if !done {
		return h, cmd
	}

	values := h.form.Values()
	user := context.model.session.User
	message, isError := "", false

	switch {
	case user == nil || user.Id <= 0:
		message, isError = "Sign in to change your password", true
	case values.password != values.confirm:
		message, isError = "Passwords do not match", true
	case len(values.password) < 8:
		message, isError = "Password must be at least 8 characters", true
	default:
		if err := context.model.stores.Users.ChangePassword(user.Id, values.current, values.password); err != nil {
			message, isError = err.Error(), true
		} else {
			message = "✓ Password changed"
			values.current, values.password, values.confirm = "", "", ""
		}
	}

	return h, tea.Batch(cmd, h.form.Reset(message, isError))
}

func (h *ChangePasswordHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)

	title := style("Change Password", m.styles.themeFunc)
	title = lipgloss.NewStyle().PaddingBottom(1).Render(title)

	content := []string{title}
	if message, isError := h.form.Message(); message != "" {
		messageStyle := m.styles.correct
		if isError {
			messageStyle = m.styles.mistake
		}
		content = append(content, style(message, messageStyle), "")
	}
	h.form.Fit(m.width)
	content = append(content, h.form.View(), "", style("enter: next/submit · esc: back", m.styles.toEnter))

	block := lipgloss.JoinVertical(lipgloss.Left, content...)
	return screen.Place(lipgloss.NewStyle().Align(lipgloss.Left).Render(block))
}
