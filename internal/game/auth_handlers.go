package game

import (
	"fmt"
	"regexp"
	"strings"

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
	form *formState[LoginFormData]
}

func NewLoginHandler(errorMessage string) *LoginHandler {
	data := &LoginFormData{}

	handler := &LoginHandler{
		BaseStateHandler: NewBaseStateHandler(StateLogin),
	}
	handler.form = newFormState(data, func(d *LoginFormData) *huh.Form {
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Email").
					Value(&d.email).
					Validate(func(str string) error {
						return validateEmail(str)
					}),
				huh.NewInput().
					Title("password").
					Value(&d.password).
					EchoMode(huh.EchoModePassword),
			),
		)
	})
	handler.form.message = errorMessage

	return handler
}

func (h *LoginHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return NewPreAuthHandler(), nil
	}

	done, cmd := h.form.Update(msg)
	if !done {
		return h, cmd
	}

	values := h.form.Values()
	authUser, err := context.model.stores.Users.AuthenticateUser(values.email, values.password)
	if err != nil {
		return h, tea.Batch(cmd, h.form.Reset("❌ "+err.Error(), true))
	}

	context.model.session.User = authUser
	context.model.session.Authenticated = true
	return NewMainMenuHandler(authUser, context.model), cmd
}

func (h *LoginHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	h.form.Fit(screen.InnerWidth())
	message, _ := h.form.Message()
	login := style("Login"+" "+message, m.styles.themeFunc)
	login = lipgloss.NewStyle().PaddingBottom(1).Render(login)

	joined := lipgloss.JoinVertical(lipgloss.Left, []string{login, h.form.View()}...)
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := screen.Place(s)

	return centeredText
}

type RegisterHandler struct {
	*BaseStateHandler
	form *formState[RegisterFormData]
}

func NewRegisterHandler(errorMessage string, email string, password string, confirmPassword string, displayName string) *RegisterHandler {
	data := &RegisterFormData{
		email:           email,
		password:        password,
		confirmPassword: confirmPassword,
		displayName:     displayName,
	}

	handler := &RegisterHandler{
		BaseStateHandler: NewBaseStateHandler(StateRegister),
	}
	handler.form = newFormState(data, buildRegisterForm)
	handler.form.message = errorMessage

	return handler
}

func buildRegisterForm(d *RegisterFormData) *huh.Form {
	return huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Email").
				Value(&d.email).
				Validate(func(str string) error {
					return validateEmail(str)
				}),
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
			huh.NewInput().
				Title("Password").
				Value(&d.password).
				EchoMode(huh.EchoModePassword).
				Validate(func(str string) error {
					if len(str) < 8 {
						return fmt.Errorf("password must be at least 8 characters")
					}
					return nil
				}),
			huh.NewInput().
				Title("Confirm Password").
				Value(&d.confirmPassword).
				EchoMode(huh.EchoModePassword),
		),
	)
}

func (h *RegisterHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return NewPreAuthHandler(), nil
	}

	done, cmd := h.form.Update(msg)
	if !done {
		return h, cmd
	}

	values := h.form.Values()
	if values.password != values.confirmPassword {
		return h, tea.Batch(cmd, h.form.Reset("❌ Passwords must match", true))
	}

	exists, err := context.model.stores.Users.EmailExists(values.email)
	if err != nil {
		return h, tea.Batch(cmd, h.form.Reset("❌ Could not check email: "+err.Error(), true))
	}
	if exists {
		return h, tea.Batch(cmd, h.form.Reset("❌ Email already exists", true))
	}

	newUser, err := context.model.stores.Users.CreateUser(values.email, values.password, values.displayName)
	if err != nil {
		return h, tea.Batch(cmd, h.form.Reset("❌ "+err.Error(), true))
	}

	context.model.session.User = newUser
	context.model.session.Authenticated = true
	return NewMainMenuHandler(newUser, context.model), cmd
}

func (h *RegisterHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	h.form.Fit(screen.InnerWidth())
	message, _ := h.form.Message()
	register := style("Register"+" "+message, m.styles.themeFunc)
	register = lipgloss.NewStyle().PaddingBottom(1).Render(register)

	joined := lipgloss.JoinVertical(lipgloss.Center, []string{register, h.form.View()}...)
	s := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := screen.Place(s)

	return centeredText
}

var emailPattern = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@([a-zA-Z0-9\-]+\.)+[a-zA-Z]{2,}$`)

// validateEmail checks the address shape the forms accept: one @, a dotted
// domain and a real top-level domain.
func validateEmail(email string) error {
	if strings.Contains(email, "..") || !emailPattern.MatchString(email) {
		return fmt.Errorf("invalid email address")
	}
	return nil
}
