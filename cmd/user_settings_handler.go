package cmd

import (
	"fmt"
	"strings"

	"termtyper/database"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

type UserSettingsHandler struct {
	*BaseStateHandler
	form *formState[UserSettingsFormData]
	user *database.ApplicationUser
}

type UserSettingsFormData struct {
	displayName string
}

func NewUserSettingsHandler(user *database.ApplicationUser) *UserSettingsHandler {
	data := &UserSettingsFormData{
		displayName: user.DisplayName,
	}

	handler := &UserSettingsHandler{
		BaseStateHandler: NewBaseStateHandler(StateUserSettings),
		user:             user,
	}
	handler.form = newFormState(data, func(d *UserSettingsFormData) *huh.Form {
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Display Name (max 20 chars)").
					Value(&d.displayName).
					Validate(func(str string) error {
						if len(str) > 20 {
							return fmt.Errorf("display name must be 20 characters or less")
						}
						if containsProfanity(str) {
							return fmt.Errorf("display name contains inappropriate language")
						}
						return nil
					}),
			),
		)
	})

	return handler
}

func (h *UserSettingsHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return NewMainMenuHandler(h.user, context.model), nil
	}

	done, cmd := h.form.Update(msg)
	if !done {
		return h, cmd
	}

	values := h.form.Values()
	message := "✓ Display name saved"
	isError := false
	if h.user.Id <= 0 {
		message = "❌ Sign in to change your display name"
		isError = true
	} else if err := context.model.stores.Users.UpdateDisplayName(h.user.Id, values.displayName); err != nil {
		message = "❌ Could not save display name: " + err.Error()
		isError = true
	} else {
		h.user.DisplayName = values.displayName
	}

	return h, tea.Batch(cmd, h.form.Reset(message, isError))
}

func (h *UserSettingsHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	h.form.Fit(m.width)

	title := style("User Settings", m.styles.themeFunc)
	title = lipgloss.NewStyle().PaddingBottom(1).Render(title)

	helpText := lipgloss.NewStyle().Faint(true).Render("enter: edit/save • esc: back")

	content := []string{title}
	if message, isError := h.form.Message(); message != "" {
		messageStyle := m.styles.correct
		if isError {
			messageStyle = m.styles.mistake
		}
		content = append(content, style(message, messageStyle), "")
	}
	content = append(content, h.form.View(), "", helpText)

	joined := lipgloss.JoinVertical(lipgloss.Left, content...)
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, s)

	return centeredText
}

// Basic profanity filter - common bad words
var profanityList = []string{
	"fuck", "shit", "ass", "bitch", "damn", "hell", "crap", "piss",
	"fucker", "motherfucker", "bastard", "douch", "douchebag",
	"asshole", "cunt", "dick", "pussy", "cock", "tit", "tits",
	"whore", "slut", "fag", "faggot", "nigger", "nigga",
}

func containsProfanity(s string) bool {
	lower := strings.ToLower(s)
	for _, word := range profanityList {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}
