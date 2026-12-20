package cmd

import (
	"fmt"
	"termtyper/database"
	"termtyper/words"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type SettingsHandler struct {
	*BaseStateHandler
	settingsCursor    int
	settingSelections []TestSetting
	saveError         string
}

type TestSetting interface {
	render(styles Styles, cfg *database.UserConfig) string
	MoveLeft()
	MoveRight()
	IsDirty(cfg *database.UserConfig) bool
	Commit(cfg *database.UserConfig)
}

type TimerSettings struct {
	timerSelection  []int
	selectionCursor int
}

type WordsSettings struct {
	wordsSelection  []int
	selectionCursor int
}

type PunctuationSettings struct {
	enabled bool
}

type ThemeSettings struct {
	themeIndex int
}

type LanguageSettings struct {
	languages       []string
	selectionCursor int
}

func NewSettingsHandler(user *database.ApplicationUser) *SettingsHandler {
	wordCountSelection := []int{15, 30, 45, 60}
	timerSelection := []int{15, 30, 60, 120}

	timerSettings := TimerSettings{
		timerSelection:  timerSelection,
		selectionCursor: findTimerIndex(user.Config, timerSelection),
	}

	wordsSettings := WordsSettings{
		wordsSelection:  wordCountSelection,
		selectionCursor: findWordsIndex(user.Config, wordCountSelection),
	}

	punctuationSettings := PunctuationSettings{
		enabled: user.Config.Punctuation,
	}

	themeSettings := ThemeSettings{
		themeIndex: GetThemeIndex(user.Config.Theme),
	}

	languageSettings := LanguageSettings{
		languages:       words.Languages(),
		selectionCursor: languageIndex(user.Config),
	}

	return &SettingsHandler{
		BaseStateHandler:  NewBaseStateHandler(StateSettings),
		settingsCursor:    0,
		settingSelections: []TestSetting{&timerSettings, &wordsSettings, &punctuationSettings, &themeSettings, &languageSettings},
	}
}

func (h *SettingsHandler) HasUnsavedChanges(cfg *database.UserConfig) bool {
	for _, setting := range h.settingSelections {
		if setting.IsDirty(cfg) {
			return true
		}
	}
	return false
}

func (h *SettingsHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	newCursor := h.settingsCursor
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			if h.HasUnsavedChanges(context.model.session.User.Config) {
				return NewUnsavedPromptHandler(h, context.model.session.User, context.model), nil
			}
			return NewMainMenuHandler(context.model.session.User, context.model), nil

		case "enter":
			h.commit(context, h.settingSelections[h.settingsCursor])

		case "up", "k":
			if h.settingsCursor == 0 {
				newCursor = len(h.settingSelections) - 1
			} else {
				newCursor--
			}

		case "down", "j":
			if h.settingsCursor == len(h.settingSelections)-1 {
				newCursor = 0
			} else {
				newCursor++
			}

		case "left", "h":
			h.settingSelections[h.settingsCursor].MoveLeft()

		case "right", "l":
			h.settingSelections[h.settingsCursor].MoveRight()

		}

	}
	h.settingsCursor = newCursor
	return h, nil
}

func (h *SettingsHandler) commit(context *StateContext, settings ...TestSetting) error {
	candidate := *context.model.session.User.Config
	for _, setting := range settings {
		setting.Commit(&candidate)
	}

	if err := context.model.stores.Config.UpdateConfig(context.model.session.User.Id, candidate); err != nil {
		h.saveError = "Failed to save settings: " + err.Error()
		return err
	}

	context.model.session.User.Config = &candidate
	h.saveError = ""
	return nil
}

func (h *SettingsHandler) SaveAllSettings(context *StateContext) bool {
	return h.commit(context, h.settingSelections...) == nil
}

func (h *SettingsHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	settings := style("Settings", m.styles.themeFunc)
	settings = lipgloss.NewStyle().PaddingBottom(1).Render(settings)

	menuItemsStyle := lipgloss.NewStyle().PaddingTop(1)
	var settingSelection []string
	for i, choice := range h.settingSelections {
		choiceShow := choice.render(m.styles, m.session.User.Config)

		choiceShow = wrapWithCursor(h.settingsCursor == i, choiceShow, m.styles.toEnter)
		choiceShow = menuItemsStyle.Render(choiceShow)
		settingSelection = append(settingSelection, choiceShow)
	}

	helpText := lipgloss.NewStyle().Faint(true).Render("\nenter: save, esc: exit")

	joined := lipgloss.JoinVertical(lipgloss.Left, append([]string{settings}, settingSelection...)...)
	if h.saveError != "" {
		joined = lipgloss.JoinVertical(lipgloss.Left, joined, style(h.saveError, m.styles.mistake))
	}
	joined = lipgloss.JoinVertical(lipgloss.Left, joined, helpText)
	renderString := lipgloss.NewStyle().Align(lipgloss.Left).Render(joined)
	centeredText := screen.Place(renderString)

	return centeredText
}

func (t *TimerSettings) render(styles Styles, cfg *database.UserConfig) string {
	var renderColor StringStyle
	formattedDuration := formatSettingsDuration(t.timerSelection[t.selectionCursor])
	if t.selectionCursor == findTimerIndex(cfg, t.timerSelection) {
		renderColor = styles.themeFunc
	} else {
		renderColor = styles.toEnter
	}
	selectionsStr := "[" + style(formattedDuration, renderColor) + "]"
	return fmt.Sprintf("%s %s", "Timer", selectionsStr)
}

func (w *WordsSettings) render(styles Styles, cfg *database.UserConfig) string {
	var renderColor StringStyle
	numberOfWords := fmt.Sprintf("%d", w.wordsSelection[w.selectionCursor])
	if w.selectionCursor == findWordsIndex(cfg, w.wordsSelection) {
		renderColor = styles.themeFunc
	} else {
		renderColor = styles.toEnter
	}
	selectionsStr := "[" + style(numberOfWords, renderColor) + "]"
	return fmt.Sprintf("%s %s", "Words", selectionsStr)
}

func findTimerIndex(config *database.UserConfig, timerSelection []int) int {
	for i, num := range timerSelection {
		if num == config.Time {
			return i
		}
	}
	return 0
}

func findWordsIndex(config *database.UserConfig, wordCountSelection []int) int {
	for i, num := range wordCountSelection {
		if num == config.Words {
			return i
		}
	}
	return 0
}

func (t *TimerSettings) MoveLeft() {
	if t.selectionCursor == 0 {
		t.selectionCursor = len(t.timerSelection) - 1
	} else {
		t.selectionCursor--
	}
}

func (t *TimerSettings) MoveRight() {
	if t.selectionCursor == len(t.timerSelection)-1 {
		t.selectionCursor = 0
	} else {
		t.selectionCursor++
	}
}

func (t *TimerSettings) IsDirty(cfg *database.UserConfig) bool {
	return t.selectionCursor != findTimerIndex(cfg, t.timerSelection)
}

func (t *TimerSettings) Commit(cfg *database.UserConfig) {
	cfg.Time = t.timerSelection[t.selectionCursor]
}

func (w *WordsSettings) MoveLeft() {
	if w.selectionCursor == 0 {
		w.selectionCursor = len(w.wordsSelection) - 1
	} else {
		w.selectionCursor--
	}
}

func (w *WordsSettings) MoveRight() {
	if w.selectionCursor == len(w.wordsSelection)-1 {
		w.selectionCursor = 0
	} else {
		w.selectionCursor++
	}
}

func (w *WordsSettings) IsDirty(cfg *database.UserConfig) bool {
	return w.selectionCursor != findWordsIndex(cfg, w.wordsSelection)
}

func (w *WordsSettings) Commit(cfg *database.UserConfig) {
	cfg.Words = w.wordsSelection[w.selectionCursor]
}

func (p *PunctuationSettings) render(styles Styles, cfg *database.UserConfig) string {
	var renderColor StringStyle
	if p.enabled == cfg.Punctuation {
		renderColor = styles.themeFunc
	} else {
		renderColor = styles.toEnter
	}
	selectionsStr := "[" + style(fmt.Sprintf("%t", p.enabled), renderColor) + "]"
	return fmt.Sprintf("%s %s", "Punctuation", selectionsStr)
}

func (p *PunctuationSettings) MoveLeft() {
	p.enabled = false
}

func (p *PunctuationSettings) MoveRight() {
	p.enabled = true
}

func (p *PunctuationSettings) IsDirty(cfg *database.UserConfig) bool {
	return p.enabled != cfg.Punctuation
}

func (p *PunctuationSettings) Commit(cfg *database.UserConfig) {
	cfg.Punctuation = p.enabled
}

func (t *ThemeSettings) render(styles Styles, cfg *database.UserConfig) string {
	var renderColor StringStyle
	if t.themeIndex == GetThemeIndex(cfg.Theme) {
		renderColor = styles.themeFunc
	} else {
		renderColor = styles.toEnter
	}
	themeName := AvailableThemes[t.themeIndex].Name
	selectionsStr := "[" + style(themeName, renderColor) + "]"
	return fmt.Sprintf("%s %s", "Theme", selectionsStr)
}

func (t *ThemeSettings) MoveLeft() {
	if t.themeIndex == 0 {
		t.themeIndex = len(AvailableThemes) - 1
	} else {
		t.themeIndex--
	}
}

func (t *ThemeSettings) MoveRight() {
	if t.themeIndex == len(AvailableThemes)-1 {
		t.themeIndex = 0
	} else {
		t.themeIndex++
	}
}

func (t *ThemeSettings) IsDirty(cfg *database.UserConfig) bool {
	return t.themeIndex != GetThemeIndex(cfg.Theme)
}

func (t *ThemeSettings) Commit(cfg *database.UserConfig) {
	cfg.Theme = AvailableThemes[t.themeIndex].Name
}

func languageIndex(cfg *database.UserConfig) int {
	name := cfg.Language
	if name == "" {
		name = words.DefaultLanguage
	}
	for i, language := range words.Languages() {
		if language == name {
			return i
		}
	}
	return 0
}

func (l *LanguageSettings) render(styles Styles, cfg *database.UserConfig) string {
	var renderColor StringStyle
	if l.selectionCursor == languageIndex(cfg) {
		renderColor = styles.themeFunc
	} else {
		renderColor = styles.toEnter
	}
	selectionsStr := "[" + style(l.languages[l.selectionCursor], renderColor) + "]"
	return fmt.Sprintf("%s %s", "Language", selectionsStr)
}

func (l *LanguageSettings) MoveLeft() {
	if l.selectionCursor == 0 {
		l.selectionCursor = len(l.languages) - 1
	} else {
		l.selectionCursor--
	}
}

func (l *LanguageSettings) MoveRight() {
	if l.selectionCursor == len(l.languages)-1 {
		l.selectionCursor = 0
	} else {
		l.selectionCursor++
	}
}

func (l *LanguageSettings) IsDirty(cfg *database.UserConfig) bool {
	return l.selectionCursor != languageIndex(cfg)
}

func (l *LanguageSettings) Commit(cfg *database.UserConfig) {
	cfg.Language = l.languages[l.selectionCursor]
}

func formatSettingsDuration(seconds int) string {
	minutes := seconds / 60
	remainingSeconds := seconds % 60
	return fmt.Sprintf("%dm%ds", minutes, remainingSeconds)
}

type UnsavedPromptHandler struct {
	*BaseStateHandler
	settingsHandler *SettingsHandler
	cursor          int
}

func NewUnsavedPromptHandler(settingsHandler *SettingsHandler, user *database.ApplicationUser, m *model) *UnsavedPromptHandler {
	return &UnsavedPromptHandler{
		BaseStateHandler: NewBaseStateHandler(StateSettingsUnsavedPrompt),
		settingsHandler:  settingsHandler,
		cursor:           0,
	}
}

func (h *UnsavedPromptHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "left", "h":
			if h.cursor == 0 {
				h.cursor = 1
			} else {
				h.cursor = 0
			}
		case "right", "l":
			if h.cursor == 1 {
				h.cursor = 0
			} else {
				h.cursor = 1
			}
		case "enter":
			if h.cursor == 0 {
				if !h.settingsHandler.SaveAllSettings(context) {
					return h.settingsHandler, nil
				}
			}
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		}
	}
	return h, nil
}

func (h *UnsavedPromptHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)

	prompt := style("You have unsaved settings. Save before exiting?", m.styles.themeFunc)

	yesOption := wrapWithCursor(h.cursor == 0, "yes", m.styles.themeFunc)
	noOption := wrapWithCursor(h.cursor == 1, "no", m.styles.toEnter)
	options := lipgloss.NewStyle().PaddingTop(1).Render(yesOption + "  " + noOption)

	joined := lipgloss.JoinVertical(lipgloss.Center, prompt, options)
	centeredText := screen.Place(joined)

	return centeredText
}
