package cmd

import (
	"fmt"
	"net/mail"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

type Login struct {
}

type Register struct {
}

type GuestLogin struct{}

type LoginFormData struct {
	email    string
	password string
}

type RegisterFormData struct {
	email           string
	password        string
	confirmPassword string
	displayName     string
}

type ForgotPassword struct {
	emailInput textinput.Model
}

type ResetPassword struct {
	inputs []textinput.Model
	cursor int
}

type LoginHandler struct {
	*BaseStateHandler
	form         *huh.Form
	formData     *LoginFormData
	errorMessage string
}

func NewLoginHandler(errorMessage string) *LoginHandler {
	data := &LoginFormData{}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Email").
				Value(&data.email),
			huh.NewInput().
				Title("password").
				Value(&data.password).
				EchoMode(huh.EchoModePassword),
		),
	)

	return &LoginHandler{
		BaseStateHandler: NewBaseStateHandler(StateLogin),
		form:             form,
		formData:         data,
		errorMessage:     errorMessage,
	}
}

func (h *LoginHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	var commands []tea.Cmd

	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return NewPreAuthHandler(), nil
	}

	updatedForm, formCmd := h.form.Update(msg)
	if f, ok := updatedForm.(*huh.Form); ok {
		h.form = f
		commands = append(commands, formCmd)
	}

	if h.form.State == huh.StateCompleted {
		authUser, err := context.model.stores.Users.AuthenticateUser(h.formData.email, h.formData.password)
		if err == nil && authUser != nil {
			context.model.session.User = authUser
			context.model.session.Authenticated = true
			newState := NewMainMenuHandler(authUser, context.model)
			return newState, tea.Batch(commands...)
		} else {
			newLoginHandler := NewLoginHandler("❌ " + err.Error())
			newLoginHandler.formData.email = h.formData.email
			commands = append(commands, newLoginHandler.form.Init())
			return newLoginHandler, tea.Batch(commands...)
		}
	}
	return h, tea.Batch(commands...)
}

func (h *LoginHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	login := style("Login"+" "+h.errorMessage, m.styles.themeFunc)
	login = lipgloss.NewStyle().PaddingBottom(1).Render(login)

	joined := lipgloss.JoinVertical(lipgloss.Left, []string{login, h.form.View()}...)
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, s)

	return centeredText
}

func (h *LoginHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateLogin]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}

type RegisterHandler struct {
	*BaseStateHandler
	form         *huh.Form
	formData     *RegisterFormData
	errorMessage string
}

func NewRegisterHandler(errorMessage string, email string, password string, confirmPassword string, displayName string) *RegisterHandler {
	data := &RegisterFormData{
		email:           email,
		password:        password,
		confirmPassword: confirmPassword,
		displayName:     displayName,
	}
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Email").
				Value(&data.email).
				Validate(func(str string) error {
					if _, err := mail.ParseAddress(str); err != nil {
						return fmt.Errorf("invalid email address")
					}
					return nil
				}),
			huh.NewInput().
				Title("Display Name (max 20 chars)").
				Value(&data.displayName).
				Validate(func(str string) error {
					if len(str) > 20 {
						return fmt.Errorf("display name must be 20 characters or less")
					}
					if containsProfanity(str) {
						return fmt.Errorf("display name contains inappropriate language")
					}
					return nil
				}),
			huh.NewInput().
				Title("Password").
				Value(&data.password).
				EchoMode(huh.EchoModePassword).
				Validate(func(str string) error {
					if len(str) < 8 {
						return fmt.Errorf("password must be at least 8 characters")
					}
					return nil
				}),
			huh.NewInput().
				Title("Confirm Password").
				Value(&data.confirmPassword).
				EchoMode(huh.EchoModePassword),
		),
	)

	return &RegisterHandler{
		BaseStateHandler: NewBaseStateHandler(StateRegister),
		form:             form,
		formData:         data,
		errorMessage:     errorMessage,
	}
}

func (h *RegisterHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	var commands []tea.Cmd

	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return NewPreAuthHandler(), nil
	}

	updatedForm, formCmd := h.form.Update(msg)
	if f, ok := updatedForm.(*huh.Form); ok {
		h.form = f
		commands = append(commands, formCmd)
	}

	if h.form.State == huh.StateCompleted {
		if h.formData.password != h.formData.confirmPassword {
			return h.recreate("❌ Passwords must match", commands)
		}

		exists, err := context.model.stores.Users.EmailExists(h.formData.email)
		if err != nil {
			return h.recreate("❌ Could not check email: "+err.Error(), commands)
		}
		if exists {
			return h.recreate("❌ Email already exists", commands)
		}

		newUser, err := context.model.stores.Users.CreateUser(h.formData.email, h.formData.password, h.formData.displayName)
		if err != nil {
			return h.recreate("❌ "+err.Error(), commands)
		}
		context.model.session.User = newUser
		context.model.session.Authenticated = true
		mainMenuHandler := NewMainMenuHandler(newUser, context.model)
		return mainMenuHandler, tea.Batch(commands...)
	}
	return h, tea.Batch(commands...)
}

func (h *RegisterHandler) recreate(errorMessage string, commands []tea.Cmd) (StateHandler, tea.Cmd) {
	newHandler := NewRegisterHandler(
		errorMessage,
		h.formData.email,
		h.formData.password,
		h.formData.confirmPassword,
		h.formData.displayName,
	)
	commands = append(commands, newHandler.form.Init())
	return newHandler, tea.Batch(commands...)
}

func (h *RegisterHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2
	register := style("Register"+" "+h.errorMessage, m.styles.themeFunc)
	register = lipgloss.NewStyle().PaddingBottom(1).Render(register)

	joined := lipgloss.JoinVertical(lipgloss.Center, []string{register, h.form.View()}...)
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, s)

	return centeredText
}

func (h *RegisterHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateRegister]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}
