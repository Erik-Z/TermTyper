package cmd

import (
	tea "charm.land/bubbletea/v2"
)

type StateType int

const (
	StatePreAuth StateType = iota
	StateLogin
	StateRegister
	StateMainMenu
	StateTimerTest
	StateZenMode
	StateWordCountTest
	StateResults
	StateSettings
	StateSettingsUnsavedPrompt
	StateUserSettings
	StateReplay
	StateProfile
	StateTestHistory
	StateLeaderboard
	StateDaily
	StateDailyChallenge
	StateChangePassword
)

type StateMachine struct {
	currentState StateType
	transitions  map[StateType][]StateType
	handlers     map[StateType]StateHandler
}

func NewStateMachine() *StateMachine {
	sm := &StateMachine{
		transitions: map[StateType][]StateType{
			StatePreAuth: {
				StateLogin,
				StateRegister,
				StateMainMenu,
			},
			StateLogin: {
				StateMainMenu,
				StatePreAuth,
			},
			StateRegister: {
				StateMainMenu,
				StatePreAuth,
			},
			StateMainMenu: {
				StatePreAuth,
				StateTimerTest,
				StateZenMode,
				StateWordCountTest,
				StateSettings,
				StateUserSettings,
				StateProfile,
				StateLeaderboard,
				StateDaily,
			},
			StateTimerTest: {
				StateResults,
				StateMainMenu,
			},
			StateZenMode: {
				StateMainMenu,
			},
			StateWordCountTest: {
				StateResults,
				StateMainMenu,
			},
			StateResults: {
				StateMainMenu,
				StateReplay,
				StateTimerTest,
				StateWordCountTest,
			},
			StateSettings: {
				StateMainMenu,
				StateSettingsUnsavedPrompt,
			},
			StateSettingsUnsavedPrompt: {
				StateMainMenu,
				StateSettings,
			},
			StateUserSettings: {
				StateMainMenu,
				StateProfile,
			},
			StateReplay: {
				StateMainMenu,
				StateResults,
				StateTimerTest,
				StateWordCountTest,
			},
			StateProfile: {
				StateMainMenu,
				StateTestHistory,
				StateUserSettings,
				StateChangePassword,
			},
			StateTestHistory: {
				StateProfile,
			},
			StateChangePassword: {
				StateProfile,
			},
			StateLeaderboard: {
				StateMainMenu,
			},
			StateDaily: {
				StateMainMenu,
				StateDailyChallenge,
			},
			StateDailyChallenge: {
				StateDaily,
			},
		},
		handlers: make(map[StateType]StateHandler),
	}

	sm.handlers[StatePreAuth] = NewPreAuthHandler()
	sm.handlers[StateLogin] = &LoginHandler{}
	sm.handlers[StateRegister] = &RegisterHandler{}
	sm.handlers[StateMainMenu] = &MainMenuHandler{}
	sm.handlers[StateTimerTest] = &TimerTestHandler{}
	sm.handlers[StateZenMode] = &ZenModeHandler{}
	sm.handlers[StateWordCountTest] = &WordCountTestHandler{}
	sm.handlers[StateResults] = &ResultsHandler{}
	sm.handlers[StateSettings] = &SettingsHandler{}
	sm.handlers[StateSettingsUnsavedPrompt] = &UnsavedPromptHandler{}
	sm.handlers[StateUserSettings] = &UserSettingsHandler{}
	sm.handlers[StateReplay] = &ReplayHandler{}
	sm.handlers[StateProfile] = NewProfileHandler()
	sm.handlers[StateTestHistory] = NewTestHistoryHandler()
	sm.handlers[StateChangePassword] = NewChangePasswordHandler()
	sm.handlers[StateLeaderboard] = NewLeaderboardHandler()
	sm.handlers[StateDaily] = NewDailyHandler()
	sm.handlers[StateDailyChallenge] = NewDailyChallengeHandler("")

	return sm
}

func (sm *StateMachine) transition(to StateType) bool {
	if to == sm.currentState {
		return true
	}
	for _, validState := range sm.transitions[sm.currentState] {
		if validState == to {
			sm.currentState = to
			return true
		}
	}
	return false
}

func (sm *StateMachine) HandleInput(msg tea.Msg, m *model) tea.Cmd {
	handler := sm.handlers[sm.currentState]
	if handler == nil {
		return nil
	}

	newHandler, cmd := handler.HandleInput(msg, &StateContext{
		model: m,
	})

	if newHandler != nil && newHandler != handler {
		next := newHandler.GetStateType()
		if sm.transition(next) {
			sm.handlers[next] = newHandler
			if enterable, ok := newHandler.(Enterable); ok {
				cmd = tea.Batch(cmd, enterable.OnEnter(&StateContext{model: m}))
			}
		}
	}

	return cmd
}

func (sm *StateMachine) Render(m *model) string {
	handler := sm.handlers[sm.currentState]
	if handler == nil {
		return ""
	}
	return handler.Render(m)
}

func (sm *StateMachine) GetCurrentState() StateType {
	return sm.currentState
}
