package game

import (
	"fmt"
	"strings"

	"termtyper/internal/game/words"
	"termtyper/internal/ports"
)

type TestSetting interface {
	render(styles Styles, cfg *ports.UserConfig) string
	MoveLeft()
	MoveRight()
	IsDirty(cfg *ports.UserConfig) bool
	Commit(cfg *ports.UserConfig)

	Label() string
	Choices() []string
	Selected() int
	Select(index int)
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

func newSettings(cfg *ports.UserConfig) []TestSetting {
	wordCountSelection := []int{15, 30, 45, 60}
	timerSelection := []int{15, 30, 60, 120}

	return []TestSetting{
		&TimerSettings{timerSelection: timerSelection, selectionCursor: findTimerIndex(cfg, timerSelection)},
		&WordsSettings{wordsSelection: wordCountSelection, selectionCursor: findWordsIndex(cfg, wordCountSelection)},
		&PunctuationSettings{enabled: cfg.Punctuation},
		&ThemeSettings{themeIndex: GetThemeIndex(cfg.Theme)},
		&LanguageSettings{languages: words.Languages(), selectionCursor: languageIndex(cfg)},
		&DifficultySettings{selectionCursor: difficultyIndex(cfg)},
	}
}

func commitSettings(context *StateContext, settings ...TestSetting) error {
	candidate := *context.model.session.User.Config
	for _, setting := range settings {
		setting.Commit(&candidate)
	}

	if context.model.session.User.Id > 0 {
		if err := context.model.stores.Config.UpdateConfig(context.model.session.User.Id, candidate); err != nil {
			return err
		}
	}

	context.model.session.User.Config = &candidate
	// A theme change should show on the next frame, not on the next screen.
	context.model.styles = createStyles(context.model.termProfile, context.model.foregroundColor, GetThemeColor(candidate.Theme))
	return nil
}

func (t *TimerSettings) render(styles Styles, cfg *ports.UserConfig) string {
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

func (w *WordsSettings) render(styles Styles, cfg *ports.UserConfig) string {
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

func findTimerIndex(config *ports.UserConfig, timerSelection []int) int {
	for i, num := range timerSelection {
		if num == config.Time {
			return i
		}
	}
	return 0
}

func findWordsIndex(config *ports.UserConfig, wordCountSelection []int) int {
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

func (t *TimerSettings) IsDirty(cfg *ports.UserConfig) bool {
	return t.selectionCursor != findTimerIndex(cfg, t.timerSelection)
}

func (t *TimerSettings) Commit(cfg *ports.UserConfig) {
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

func (w *WordsSettings) IsDirty(cfg *ports.UserConfig) bool {
	return w.selectionCursor != findWordsIndex(cfg, w.wordsSelection)
}

func (w *WordsSettings) Commit(cfg *ports.UserConfig) {
	cfg.Words = w.wordsSelection[w.selectionCursor]
}

func (p *PunctuationSettings) render(styles Styles, cfg *ports.UserConfig) string {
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

func (p *PunctuationSettings) IsDirty(cfg *ports.UserConfig) bool {
	return p.enabled != cfg.Punctuation
}

func (p *PunctuationSettings) Commit(cfg *ports.UserConfig) {
	cfg.Punctuation = p.enabled
}

func (t *ThemeSettings) render(styles Styles, cfg *ports.UserConfig) string {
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

func (t *ThemeSettings) IsDirty(cfg *ports.UserConfig) bool {
	return t.themeIndex != GetThemeIndex(cfg.Theme)
}

func (t *ThemeSettings) Commit(cfg *ports.UserConfig) {
	cfg.Theme = AvailableThemes[t.themeIndex].Name
}

func languageIndex(cfg *ports.UserConfig) int {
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

func (l *LanguageSettings) render(styles Styles, cfg *ports.UserConfig) string {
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

func (l *LanguageSettings) IsDirty(cfg *ports.UserConfig) bool {
	return l.selectionCursor != languageIndex(cfg)
}

func (l *LanguageSettings) Commit(cfg *ports.UserConfig) {
	cfg.Language = l.languages[l.selectionCursor]
}

func (l *LanguageSettings) Label() string { return "Language" }

func (l *LanguageSettings) Choices() []string { return l.languages }
func (l *LanguageSettings) Selected() int     { return l.selectionCursor }
func (l *LanguageSettings) Select(index int)  { l.selectionCursor = index }

func formatSettingsDuration(seconds int) string {
	minutes := seconds / 60
	remainingSeconds := seconds % 60
	return fmt.Sprintf("%dm%ds", minutes, remainingSeconds)
}

func (t *TimerSettings) Label() string { return "Timer" }

func (t *TimerSettings) Choices() []string {
	out := make([]string, len(t.timerSelection))
	for i, seconds := range t.timerSelection {
		out[i] = formatSettingsDuration(seconds)
	}
	return out
}

func (t *TimerSettings) Selected() int    { return t.selectionCursor }
func (t *TimerSettings) Select(index int) { t.selectionCursor = index }

func (w *WordsSettings) Label() string { return "Words" }

func (w *WordsSettings) Choices() []string {
	out := make([]string, len(w.wordsSelection))
	for i, count := range w.wordsSelection {
		out[i] = fmt.Sprintf("%d", count)
	}
	return out
}

func (w *WordsSettings) Selected() int    { return w.selectionCursor }
func (w *WordsSettings) Select(index int) { w.selectionCursor = index }

func (p *PunctuationSettings) Label() string { return "Punctuation" }

func (p *PunctuationSettings) Choices() []string { return []string{"false", "true"} }

func (p *PunctuationSettings) Selected() int {
	if p.enabled {
		return 1
	}
	return 0
}

func (p *PunctuationSettings) Select(index int) { p.enabled = index == 1 }

func (t *ThemeSettings) Label() string { return "Theme" }

func (t *ThemeSettings) Choices() []string {
	out := make([]string, len(AvailableThemes))
	for i, theme := range AvailableThemes {
		out[i] = theme.Name
	}
	return out
}

func (t *ThemeSettings) Selected() int    { return t.themeIndex }
func (t *ThemeSettings) Select(index int) { t.themeIndex = index }

var AvailableDifficulties = []string{"Normal", "Expert", "Master"}

func difficultyIndex(cfg *ports.UserConfig) int {
	name := cfg.Difficulty
	if name == "" {
		name = "normal"
	}
	for i, d := range AvailableDifficulties {
		if strings.EqualFold(d, name) {
			return i
		}
	}
	return 0
}

type DifficultySettings struct {
	selectionCursor int
}

func (d *DifficultySettings) render(styles Styles, cfg *ports.UserConfig) string {
	var renderColor StringStyle
	if d.selectionCursor == difficultyIndex(cfg) {
		renderColor = styles.themeFunc
	} else {
		renderColor = styles.toEnter
	}
	selectionsStr := "[" + style(AvailableDifficulties[d.selectionCursor], renderColor) + "]"
	return fmt.Sprintf("%s %s", "Difficulty", selectionsStr)
}

func (d *DifficultySettings) MoveLeft() {
	if d.selectionCursor == 0 {
		d.selectionCursor = len(AvailableDifficulties) - 1
	} else {
		d.selectionCursor--
	}
}

func (d *DifficultySettings) MoveRight() {
	if d.selectionCursor == len(AvailableDifficulties)-1 {
		d.selectionCursor = 0
	} else {
		d.selectionCursor++
	}
}

func (d *DifficultySettings) IsDirty(cfg *ports.UserConfig) bool {
	return d.selectionCursor != difficultyIndex(cfg)
}

func (d *DifficultySettings) Commit(cfg *ports.UserConfig) {
	cfg.Difficulty = strings.ToLower(AvailableDifficulties[d.selectionCursor])
}

func (d *DifficultySettings) Label() string { return "Difficulty" }

func (d *DifficultySettings) Choices() []string { return AvailableDifficulties }

func (d *DifficultySettings) Selected() int    { return d.selectionCursor }
func (d *DifficultySettings) Select(index int) { d.selectionCursor = index }
