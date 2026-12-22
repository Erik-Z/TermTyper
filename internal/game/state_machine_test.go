package game

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

type fakeHandler struct {
	*BaseStateHandler
	next   StateHandler
	cmd    tea.Cmd
	render string
}

func newFakeHandler(state StateType) *fakeHandler {
	return &fakeHandler{
		BaseStateHandler: NewBaseStateHandler(state),
		render:           "fake",
	}
}

func (f *fakeHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	return f.next, f.cmd
}

func (f *fakeHandler) Render(m *model) string { return f.render }

func TestNewStateMachine(t *testing.T) {
	sm := NewStateMachine()

	if sm == nil {
		t.Fatal("state machine should not be nil")
	}

	if sm.GetCurrentState() != StatePreAuth {
		t.Errorf("initial state should be StatePreAuth, got %d", sm.GetCurrentState())
	}

	if _, ok := sm.handlers[StatePreAuth].(*PreAuthHandler); !ok {
		t.Error("initial handler should be a PreAuthHandler")
	}
}

func TestStateMachineFollowsReturnedHandler(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()

	next := newFakeHandler(StateMainMenu)
	current := newFakeHandler(StatePreAuth)
	current.next = next
	sm.handlers[StatePreAuth] = current

	sm.HandleInput(nil, m)

	if sm.GetCurrentState() != StateMainMenu {
		t.Errorf("state = %d, want StateMainMenu", sm.GetCurrentState())
	}
	if sm.handlers[StateMainMenu] != next {
		t.Error("handler should be stored under the new state")
	}
}

func TestStateMachineRejectsIllegalMove(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()

	current := newFakeHandler(StatePreAuth)
	current.next = newFakeHandler(StateTimerTest) // not reachable from PreAuth
	sm.handlers[StatePreAuth] = current

	sm.HandleInput(nil, m)

	if sm.GetCurrentState() != StatePreAuth {
		t.Errorf("state = %d, want StatePreAuth", sm.GetCurrentState())
	}
	if sm.handlers[StatePreAuth] != current {
		t.Error("handler should not be replaced on an illegal move")
	}
}

func TestStateMachineAllowsSameState(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()

	next := newFakeHandler(StatePreAuth)
	current := newFakeHandler(StatePreAuth)
	current.next = next
	sm.handlers[StatePreAuth] = current

	sm.HandleInput(nil, m)

	if sm.handlers[StatePreAuth] != next {
		t.Error("same-state handler should replace the current one")
	}
}

func TestStateMachineAllowsReplayToTest(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()
	sm.currentState = StateReplay

	current := newFakeHandler(StateReplay)
	current.next = newFakeHandler(StateTimerTest)
	sm.handlers[StateReplay] = current

	sm.HandleInput(nil, m)

	if sm.GetCurrentState() != StateTimerTest {
		t.Errorf("state = %d, want StateTimerTest", sm.GetCurrentState())
	}
}

func TestStateMachineReturnsHandlerCmd(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()

	want := tea.Cmd(func() tea.Msg { return nil })
	current := newFakeHandler(StatePreAuth)
	current.cmd = want
	sm.handlers[StatePreAuth] = current

	if got := sm.HandleInput(nil, m); got == nil {
		t.Error("expected the handler's command to be returned")
	}
}

func TestStateMachineAllowsLogoutFromMainMenu(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()
	sm.currentState = StateMainMenu

	current := newFakeHandler(StateMainMenu)
	current.next = newFakeHandler(StatePreAuth)
	sm.handlers[StateMainMenu] = current

	sm.HandleInput(nil, m)

	if sm.GetCurrentState() != StatePreAuth {
		t.Errorf("state = %d, want StatePreAuth (logout must be an allowed move)", sm.GetCurrentState())
	}
}

func TestStateMachineAllowsProfileRoundTrip(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()
	sm.currentState = StateMainMenu

	toProfile := newFakeHandler(StateProfile)
	sm.handlers[StateMainMenu] = &fakeHandler{BaseStateHandler: NewBaseStateHandler(StateMainMenu), next: toProfile}
	sm.HandleInput(nil, m)

	if sm.GetCurrentState() != StateProfile {
		t.Fatalf("state = %d, want StateProfile", sm.GetCurrentState())
	}

	// Both profile sub-pages must be reachable and must lead back.
	for _, sub := range []StateType{StateTestHistory, StateUserSettings, StateChangePassword} {
		sm.handlers[StateProfile] = &fakeHandler{BaseStateHandler: NewBaseStateHandler(StateProfile), next: newFakeHandler(sub)}
		sm.HandleInput(nil, m)
		if sm.GetCurrentState() != sub {
			t.Fatalf("state = %d, want %d", sm.GetCurrentState(), sub)
		}

		sm.handlers[sub] = &fakeHandler{BaseStateHandler: NewBaseStateHandler(sub), next: newFakeHandler(StateProfile)}
		sm.HandleInput(nil, m)
		if sm.GetCurrentState() != StateProfile {
			t.Fatalf("state = %d, want StateProfile (back from %d)", sm.GetCurrentState(), sub)
		}
	}

	toMenu := newFakeHandler(StateMainMenu)
	sm.handlers[StateProfile] = &fakeHandler{BaseStateHandler: NewBaseStateHandler(StateProfile), next: toMenu}
	sm.HandleInput(nil, m)

	if sm.GetCurrentState() != StateMainMenu {
		t.Errorf("state = %d, want StateMainMenu", sm.GetCurrentState())
	}
}

func TestStateMachineAllowsLeaderboardRoundTrip(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()
	sm.currentState = StateMainMenu

	sm.handlers[StateMainMenu] = &fakeHandler{BaseStateHandler: NewBaseStateHandler(StateMainMenu), next: newFakeHandler(StateLeaderboard)}
	sm.HandleInput(nil, m)
	if sm.GetCurrentState() != StateLeaderboard {
		t.Fatalf("state = %d, want StateLeaderboard", sm.GetCurrentState())
	}

	sm.handlers[StateLeaderboard] = &fakeHandler{BaseStateHandler: NewBaseStateHandler(StateLeaderboard), next: newFakeHandler(StateMainMenu)}
	sm.HandleInput(nil, m)
	if sm.GetCurrentState() != StateMainMenu {
		t.Errorf("state = %d, want StateMainMenu", sm.GetCurrentState())
	}
}

func TestStateMachineRender(t *testing.T) {
	m := &model{}
	sm := NewStateMachine()

	fake := newFakeHandler(StatePreAuth)
	fake.render = "hello"
	sm.handlers[StatePreAuth] = fake

	if got := sm.Render(m); got != "hello" {
		t.Errorf("render = %q, want %q", got, "hello")
	}
}
