package cmd

import (
	"errors"
	"testing"

	"termtyper/database"
	wordlists "termtyper/words"
)

type fakeConfigStore struct {
	saved *database.UserConfig
	err   error
}

func (f *fakeConfigStore) Config(userID int64) (database.UserConfig, error) {
	if f.saved == nil {
		return database.UserConfig{}, errors.New("no config")
	}
	return *f.saved, nil
}

func (f *fakeConfigStore) UpdateConfig(userID int64, cfg database.UserConfig) error {
	if f.err != nil {
		return f.err
	}
	f.saved = &cfg
	return nil
}

func TestSettingsAreDirtyAndCommit(t *testing.T) {
	cfg := database.UserConfig{Time: 30, Words: 30, Punctuation: false, Theme: AvailableThemes[0].Name}
	timerSelection := []int{15, 30, 60, 120}
	wordsSelection := []int{15, 30, 45, 60}

	timer := &TimerSettings{timerSelection: timerSelection, selectionCursor: findTimerIndex(&cfg, timerSelection)}
	if timer.IsDirty(&cfg) {
		t.Error("timer should start clean")
	}
	timer.MoveRight()
	if !timer.IsDirty(&cfg) {
		t.Error("timer should be dirty after moving")
	}
	timerNext := cfg
	timer.Commit(&timerNext)
	if timerNext.Time != 60 {
		t.Errorf("timer commit = %d, want 60", timerNext.Time)
	}
	if cfg.Time != 30 {
		t.Error("commit must not mutate the original config")
	}

	words := &WordsSettings{wordsSelection: wordsSelection, selectionCursor: findWordsIndex(&cfg, wordsSelection)}
	if words.IsDirty(&cfg) {
		t.Error("words should start clean")
	}
	words.MoveLeft()
	wordsNext := cfg
	words.Commit(&wordsNext)
	if wordsNext.Words != 15 {
		t.Errorf("words commit = %d, want 15", wordsNext.Words)
	}

	punctuation := &PunctuationSettings{enabled: cfg.Punctuation}
	if punctuation.IsDirty(&cfg) {
		t.Error("punctuation should start clean")
	}
	punctuation.MoveRight()
	punctNext := cfg
	punctuation.Commit(&punctNext)
	if !punctNext.Punctuation {
		t.Error("punctuation commit should enable it")
	}

	theme := &ThemeSettings{themeIndex: GetThemeIndex(cfg.Theme)}
	if theme.IsDirty(&cfg) {
		t.Error("theme should start clean")
	}
	theme.MoveRight()
	themeNext := cfg
	theme.Commit(&themeNext)
	if themeNext.Theme != AvailableThemes[1].Name {
		t.Errorf("theme commit = %q, want %q", themeNext.Theme, AvailableThemes[1].Name)
	}

	language := &LanguageSettings{languages: wordlists.Languages(), selectionCursor: languageIndex(&cfg)}
	if language.IsDirty(&cfg) {
		t.Error("language should start clean")
	}
	language.MoveRight()
	if !language.IsDirty(&cfg) {
		t.Error("language should be dirty after moving")
	}
	languageNext := cfg
	language.Commit(&languageNext)
	wantLanguage := wordlists.Languages()[(languageIndex(&cfg)+1)%len(wordlists.Languages())]
	if languageNext.Language != wantLanguage {
		t.Errorf("language commit = %q, want %q", languageNext.Language, wantLanguage)
	}
}

func TestSettingsCommitAdoptsOnlyOnSuccess(t *testing.T) {
	userConfig := database.UserConfig{Time: 30, Words: 30}
	session := &Session{User: &database.ApplicationUser{Id: 1, Config: &userConfig}}
	store := &fakeConfigStore{}
	m := &model{
		session: session,
		stores:  database.Stores{Config: store},
	}
	context := &StateContext{model: m}

	handler := NewSettingsHandler(session.User)
	handler.settingSelections[0].MoveRight() // timer: 30 -> 60

	store.err = errors.New("db is down")
	if err := handler.commit(context, handler.settingSelections[0]); err == nil {
		t.Fatal("expected commit to fail")
	}
	if session.User.Config.Time != 30 {
		t.Errorf("config changed on failed save: %d", session.User.Config.Time)
	}
	if handler.saveError == "" {
		t.Error("expected an error message after a failed save")
	}
	if !handler.settingSelections[0].IsDirty(session.User.Config) {
		t.Error("setting should stay dirty after a failed save")
	}

	store.err = nil
	if err := handler.commit(context, handler.settingSelections[0]); err != nil {
		t.Fatalf("commit failed: %v", err)
	}
	if session.User.Config.Time != 60 {
		t.Errorf("config = %d, want 60", session.User.Config.Time)
	}
	if handler.saveError != "" {
		t.Errorf("error message not cleared: %q", handler.saveError)
	}
}
