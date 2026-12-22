//go:build steam && windows

package steam

import (
	"reflect"
	"testing"
	"time"
	"unsafe"

	"termtyper/internal/ports"
)

// TestNetworkingLayoutOffsets pins the field offsets of the structures that
// are read through C pointers. The sizes are compile-time asserted in
// steam_api.go; these offsets are the part a size check cannot catch.
func TestNetworkingLayoutOffsets(t *testing.T) {
	var (
		identity steamNetworkingIdentity
		msg      steamNetworkingMessage
		info     steamNetConnectionInfo
		status   steamNetConnectionStatusChanged
	)
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"SteamNetworkingIdentity.m_un", unsafe.Offsetof(identity.Un), 8},
		{"SteamNetworkingMessage_t.m_pData", unsafe.Offsetof(msg.Data), 0},
		{"SteamNetworkingMessage_t.m_cbSize", unsafe.Offsetof(msg.Size), 8},
		{"SteamNetworkingMessage_t.m_conn", unsafe.Offsetof(msg.Conn), 12},
		{"SteamNetworkingMessage_t.m_identityPeer", unsafe.Offsetof(msg.IdentityPeer), 16},
		{"SteamNetworkingMessage_t.m_nConnUserData", unsafe.Offsetof(msg.ConnUserData), 152},
		{"SteamNetworkingMessage_t.m_usecTimeReceived", unsafe.Offsetof(msg.UsecTimeReceived), 160},
		{"SteamNetworkingMessage_t.m_nMessageNumber", unsafe.Offsetof(msg.MessageNumber), 168},
		{"SteamNetworkingMessage_t.m_pfnFreeData", unsafe.Offsetof(msg.PfnFreeData), 176},
		{"SteamNetworkingMessage_t.m_pfnRelease", unsafe.Offsetof(msg.PfnRelease), 184},
		{"SteamNetworkingMessage_t.m_nChannel", unsafe.Offsetof(msg.Channel), 192},
		{"SteamNetworkingMessage_t.m_nFlags", unsafe.Offsetof(msg.Flags), 196},
		{"SteamNetworkingMessage_t.m_nUserData", unsafe.Offsetof(msg.UserData), 200},
		{"SteamNetworkingMessage_t.m_idxLane", unsafe.Offsetof(msg.IdxLane), 208},
		{"SteamNetConnectionInfo_t.m_hListenSocket", unsafe.Offsetof(info.ListenSocket), 144},
		{"SteamNetConnectionInfo_t.m_eState", unsafe.Offsetof(info.State), 176},
		{"SteamNetConnectionStatusChangedCallback_t.m_info", unsafe.Offsetof(status.Info), 8},
		{"SteamNetConnectionStatusChangedCallback_t.m_eOldState", unsafe.Offsetof(status.OldState), 704},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s offset = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestMemberSetUpdate(t *testing.T) {
	var m memberSet
	changed, entered, left := m.update([]uint64{1, 2})
	if !changed || len(entered) != 2 || len(left) != 0 {
		t.Fatalf("first update = %v, %v, %v", changed, entered, left)
	}
	changed, entered, left = m.update([]uint64{2, 3})
	if !changed || !reflect.DeepEqual(entered, []uint64{3}) || !reflect.DeepEqual(left, []uint64{1}) {
		t.Fatalf("second update = %v, %v, %v", changed, entered, left)
	}
	changed, entered, left = m.update([]uint64{3, 2})
	if changed || entered != nil || left != nil {
		t.Fatalf("reordered update = %v, %v, %v", changed, entered, left)
	}
}

func TestPollCallResults(t *testing.T) {
	old := pendingCalls
	defer func() { pendingCalls = old }()
	pendingCalls = map[uint64]*pendingCall{}

	ran := 0
	pendingCalls[1] = &pendingCall{poll: func() ([]func(), bool) {
		return []func(){func() { ran++ }}, true
	}}
	pendingCalls[2] = &pendingCall{poll: func() ([]func(), bool) {
		return nil, false
	}}

	runAll(pollCallResultsLocked())
	if ran != 1 {
		t.Fatalf("ran %d delivery closures, want 1", ran)
	}
	if len(pendingCalls) != 1 {
		t.Fatalf("pendingCalls has %d entries, want 1", len(pendingCalls))
	}
	if _, ok := pendingCalls[2]; !ok {
		t.Fatal("unfinished call was dropped")
	}
}

func newRaceTestSession() (*steamRaceSession, *[]ports.RaceEvent) {
	var events []ports.RaceEvent
	s := &steamRaceSession{
		name:       "me",
		notify:     func(e ports.RaceEvent) { events = append(events, e) },
		conns:      map[uint32]uint64{},
		connByPeer: map[uint64]uint32{},
		connState:  map[uint32]int32{},
		code:       "ROOM",
	}
	return s, &events
}

func TestRacePacketEvents(t *testing.T) {
	s, events := newRaceTestSession()
	if out := s.handlePacketLocked(encodeProgress(1, 10)); out != nil {
		t.Fatal("progress before start produced events")
	}

	startAt := time.Unix(0, 99)
	runAll(s.handlePacketLocked(encodeStart([]rune("hello"), startAt)))
	runAll(s.handlePacketLocked(encodeProgress(3, 30)))
	runAll(s.handlePacketLocked(encodeFinish(72)))

	got := *events
	if len(got) != 3 {
		t.Fatalf("got %d events, want 3: %+v", len(got), got)
	}
	if got[0].Kind != ports.RaceStarted || string(got[0].Target) != "hello" || !got[0].StartAt.Equal(startAt) {
		t.Fatalf("start event = %+v", got[0])
	}
	if got[1].Kind != ports.RaceProgress || got[1].OpponentProgress != 3 || got[1].OpponentWPM != 30 {
		t.Fatalf("progress event = %+v", got[1])
	}
	if got[2].Kind != ports.RaceFinished || got[2].SelfWon || got[2].OpponentWPM != 72 {
		t.Fatalf("finish event = %+v", got[2])
	}
	if s.racing {
		t.Fatal("session is still racing after the opponent finished")
	}
}

func TestRaceLeavePacket(t *testing.T) {
	s, events := newRaceTestSession()
	runAll(s.handlePacketLocked([]byte{packetLeave}))
	got := *events
	if len(got) != 2 || got[0].Kind != ports.RaceOpponentLeft || got[1].Kind != ports.RaceWaiting {
		t.Fatalf("leave events = %+v", got)
	}
}

func TestEnterLobbyFailure(t *testing.T) {
	s, events := newRaceTestSession()
	runAll(s.enterLobbyResultLocked(42, 2))
	got := *events
	if len(got) != 1 || got[0].Kind != ports.RaceWaiting || got[0].Room != "" {
		t.Fatalf("events = %+v", got)
	}
}

func TestLobbyChatMsgQueue(t *testing.T) {
	oldSession, oldIdentity := activeSession, steamIdentity
	defer func() { activeSession, steamIdentity = oldSession, oldIdentity }()

	s, _ := newRaceTestSession()
	s.lobby = 42
	activeSession = s
	steamIdentity = Identity{SteamID: 7, Name: "me"}

	handleLobbyChatMsgLocked(&lobbyChatMsg{LobbyID: 42, UserID: 8, ChatID: 5})
	handleLobbyChatMsgLocked(&lobbyChatMsg{LobbyID: 42, UserID: 7, ChatID: 6}) // self
	handleLobbyChatMsgLocked(&lobbyChatMsg{LobbyID: 43, UserID: 8, ChatID: 7}) // other lobby

	if !reflect.DeepEqual(s.chatQueue, []int32{5}) {
		t.Fatalf("chatQueue = %v, want [5]", s.chatQueue)
	}
}

func TestSelfRemovedResetsLobby(t *testing.T) {
	oldSession, oldIdentity := activeSession, steamIdentity
	defer func() { activeSession, steamIdentity = oldSession, oldIdentity }()

	s, events := newRaceTestSession()
	s.lobby = 42
	activeSession = s
	steamIdentity = Identity{SteamID: 7, Name: "me"}

	runAll(handleLobbyChatUpdateLocked(&lobbyChatUpdate{LobbyID: 42, UserChanged: 7, StateChange: chatMemberLeft}))

	got := *events
	if len(got) != 1 || got[0].Kind != ports.RaceWaiting || got[0].Room != "" {
		t.Fatalf("events = %+v", got)
	}
	if s.lobby != 0 || len(s.conns) != 0 {
		t.Fatalf("session not reset: lobby=%d conns=%v", s.lobby, s.conns)
	}
}
