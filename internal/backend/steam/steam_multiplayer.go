//go:build steam && windows

package steam

// Steam multiplayer: lobbies over ISteamMatchmaking and race packets over
// ISteamNetworkingSockets P2P connections.
//
// Everything is driven by the tick pump in steam_works.go: async lobby calls
// are polled through SteamAPI_ManualDispatch_GetAPICallResult, lobby state is
// polled with GetNumLobbyMembers/GetLobbyMemberByIndex/GetLobbyData every
// tick, and P2P packets are drained with ReceiveMessagesOnConnection. The
// callback queue is only used for what cannot be polled: lobby chat message
// IDs, lobby membership hints and incoming connection handles.

import (
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"termtyper/internal/ports"
)

const (
	lobbyEnterSuccess = 1 // k_EChatRoomEnterResponseSuccess

	lobbyTypePublic      = 2 // k_ELobbyTypePublic
	lobbyComparisonEqual = 0 // k_ELobbyComparisonEqual

	lobbyKeyMode  = "mode"
	lobbyKeyCode  = "code"
	lobbyModeRace = "race"
	lobbyKeyName  = "name"

	resultOK = 1 // k_EResultOK

	chatMemberEntered      = 0x0001
	chatMemberLeft         = 0x0002
	chatMemberDisconnected = 0x0004
	chatMemberKicked       = 0x0008
	chatMemberBanned       = 0x0010

	connStateNone                 = 0
	connStateConnecting           = 1
	connStateFindingRoute         = 2
	connStateConnected            = 3
	connStateClosedByPeer         = 4
	connStateProblemDetectedLocal = 5

	sendReliable = 8 // k_nSteamNetworkingSend_Reliable
	sendResultOK = 1 // k_EResultOK
)

// memberSet tracks the lobby members seen by polling and reports the diff.
type memberSet struct {
	IDs []uint64
}

// update replaces the set and reports what changed.
func (m *memberSet) update(ids []uint64) (changed bool, entered, left []uint64) {
	old := make(map[uint64]bool, len(m.IDs))
	for _, id := range m.IDs {
		old[id] = true
	}
	now := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		now[id] = true
		if !old[id] {
			entered = append(entered, id)
		}
	}
	for _, id := range m.IDs {
		if !now[id] {
			left = append(left, id)
		}
	}
	if len(entered) == 0 && len(left) == 0 && len(ids) == len(m.IDs) {
		return false, nil, nil
	}
	m.IDs = append(m.IDs[:0], ids...)
	return true, entered, left
}

// SteamMultiplayer implements ports.Multiplayer over Steam lobbies and P2P
// connections.
type SteamMultiplayer struct{}

var _ ports.Multiplayer = (*SteamMultiplayer)(nil)

// NewSteamMultiplayer returns the Steam multiplayer hub.
func NewSteamMultiplayer() *SteamMultiplayer { return &SteamMultiplayer{} }

// Join registers one player. It implements ports.Multiplayer.
func (m *SteamMultiplayer) Join(name string, newTarget func() []rune, notify func(ports.RaceEvent), done <-chan struct{}) ports.RaceSession {
	s := &steamRaceSession{
		name:       name,
		newTarget:  newTarget,
		notify:     notify,
		conns:      map[uint32]uint64{},
		connByPeer: map[uint64]uint32{},
		connState:  map[uint32]int32{},
	}

	steamMu.Lock()
	if activeSession != nil {
		activeSession.leaveLocked()
	}
	activeSession = s
	steamMu.Unlock()

	if done != nil {
		go func() {
			<-done
			s.Leave()
		}()
	}
	return s
}

// steamRaceSession is one player's handle on the Steam lobby. Its methods are
// safe for concurrent use; its fields are guarded by steamMu.
type steamRaceSession struct {
	name      string
	newTarget func() []rune
	notify    func(ports.RaceEvent)

	lobby        uint64
	code         string
	opponent     string
	opponentID   uint64
	conns        map[uint32]uint64 // connection handle -> remote SteamID
	connByPeer   map[uint64]uint32 // remote SteamID -> connection handle
	connState    map[uint32]int32  // last polled ESteamNetworkingConnectionState
	members      memberSet
	chatQueue    []int32 // lobby chat IDs queued by LobbyChatMsg_t
	racing       bool
	target       []rune
	startAt      time.Time
	selfProgress int
	selfWPM      float64
	oppProgress  int
	oppWPM       float64
	finished     bool
	rematch      bool
	oppRematch   bool
	left         bool
}

var _ ports.RaceSession = (*steamRaceSession)(nil)

// emitLocked turns events into delivery closures. Must be called with steamMu
// held; the closures must run after it is released.
func (s *steamRaceSession) emitLocked(events ...ports.RaceEvent) []func() {
	var deliver []func()
	for _, event := range events {
		event := event
		deliver = append(deliver, func() {
			if s.notify != nil {
				s.notify(event)
			}
		})
	}
	return deliver
}

// deliver runs public-method events after unlocking.
func (s *steamRaceSession) deliver(events []func()) {
	steamMu.Unlock()
	runAll(events)
}

// ---------------------------------------------------------------------------
// Matchmaking
// ---------------------------------------------------------------------------

// Matchmake joins the first open race lobby, creating one when none is found.
// The room code arrives with the RaceWaiting event because Steam answers
// asynchronously.
func (s *steamRaceSession) Matchmake() string {
	steamMu.Lock()
	defer steamMu.Unlock()
	if !steamReady.Load() {
		return ""
	}

	mm := steamInterfaces.matchmaking
	fnAddRequestLobbyListStringFilter(mm, lobbyKeyMode, lobbyModeRace, lobbyComparisonEqual)
	fnAddRequestLobbyListFilterSlotsAvailable(mm, 1)
	call := fnRequestLobbyList(mm)
	registerCallResult(call, cbLobbyMatchList, func(r lobbyMatchList, failed bool) []func() {
		if failed || r.Count == 0 {
			s.createLobbyLocked()
			return nil
		}
		lobby := fnGetLobbyByIndex(mm, 0)
		if lobby == 0 {
			s.createLobbyLocked()
			return nil
		}
		s.joinLobbyLocked(lobby)
		return nil
	})
	return ""
}

// CreateRoom opens a fresh public lobby. The room code arrives with the
// RaceWaiting event once Steam has created and entered the lobby.
func (s *steamRaceSession) CreateRoom() string {
	steamMu.Lock()
	defer steamMu.Unlock()
	if !steamReady.Load() {
		return ""
	}
	s.createLobbyLocked()
	return ""
}

// JoinRoom enters the lobby encoded in the room code.
func (s *steamRaceSession) JoinRoom(code string) (string, error) {
	lobby, err := parseLobbyCode(code)
	if err != nil || lobby == 0 {
		return "", ErrInvalidRoomCode
	}
	steamMu.Lock()
	defer steamMu.Unlock()
	if !steamReady.Load() {
		return "", ErrSteamUnavailable
	}
	s.joinLobbyLocked(lobby)
	return lobbyCode(lobby), nil
}

// createLobbyLocked asks Steam for a lobby and enters it on success.
func (s *steamRaceSession) createLobbyLocked() {
	call := fnCreateLobby(steamInterfaces.matchmaking, lobbyTypePublic, 2)
	registerCallResult(call, cbLobbyCreated, func(r lobbyCreated, failed bool) []func() {
		if failed || r.Result != resultOK || r.Lobby == 0 {
			return s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: ""})
		}
		return s.enterLobbyLocked(r.Lobby)
	})
}

// joinLobbyLocked asks Steam to enter an existing lobby.
func (s *steamRaceSession) joinLobbyLocked(lobby uint64) {
	call := fnJoinLobby(steamInterfaces.matchmaking, lobby)
	registerCallResult(call, cbLobbyEnter, func(e lobbyEnter, failed bool) []func() {
		if failed {
			return s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: ""})
		}
		return s.enterLobbyResultLocked(e.LobbyID, e.EnterResponse)
	})
}

// enterLobbyResultLocked handles a LobbyEnter_t from either the call result or
// the callback queue.
func (s *steamRaceSession) enterLobbyResultLocked(lobby uint64, response uint32) []func() {
	if response != lobbyEnterSuccess {
		return s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: ""})
	}
	return s.enterLobbyLocked(lobby)
}

// enterLobbyLocked publishes the lobby metadata, connects to the other
// members and tells the game it is waiting in the room. It is idempotent.
func (s *steamRaceSession) enterLobbyLocked(lobby uint64) []func() {
	if lobby == 0 || s.lobby == lobby {
		return nil
	}
	if s.lobby != 0 {
		s.closePeerLocked()
		fnLeaveLobby(steamInterfaces.matchmaking, s.lobby)
	}

	s.lobby = lobby
	s.code = lobbyCode(lobby)
	s.left = false
	s.chatQueue = nil
	s.members = memberSet{}

	mm := steamInterfaces.matchmaking
	fnSetLobbyJoinable(mm, lobby, true)
	fnSetLobbyData(mm, lobby, lobbyKeyMode, lobbyModeRace)
	fnSetLobbyData(mm, lobby, lobbyKeyCode, s.code)
	fnSetLobbyMemberData(mm, lobby, lobbyKeyName, s.name)
	ensureListenSocketLocked()

	members := s.readMembersLocked()
	s.members.update(members)
	s.refreshOpponentLocked()
	for _, id := range members {
		if id != steamIdentity.SteamID {
			s.connectToLocked(id)
		}
	}
	return s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: s.code, Opponent: s.opponent})
}

// readMembersLocked polls the lobby member list.
func (s *steamRaceSession) readMembersLocked() []uint64 {
	if s.lobby == 0 {
		return nil
	}
	mm := steamInterfaces.matchmaking
	count := int(fnGetNumLobbyMembers(mm, s.lobby))
	if count < 0 {
		count = 0
	}
	members := make([]uint64, 0, count)
	for i := 0; i < count; i++ {
		if id := fnGetLobbyMemberByIndex(mm, s.lobby, int32(i)); id != 0 {
			members = append(members, id)
		}
	}
	return members
}

// refreshOpponentLocked finds the other lobby member and their name.
func (s *steamRaceSession) refreshOpponentLocked() {
	s.opponent, s.opponentID = "", 0
	if s.lobby == 0 {
		return
	}
	mm := steamInterfaces.matchmaking
	for _, member := range s.members.IDs {
		if member == 0 || member == steamIdentity.SteamID {
			continue
		}
		s.opponentID = member
		s.opponent = fnGetLobbyMemberData(mm, s.lobby, member, lobbyKeyName)
		if s.opponent == "" {
			s.opponent = "opponent"
		}
		return
	}
}

// ---------------------------------------------------------------------------
// Per-tick polling
// ---------------------------------------------------------------------------

// pollLobbyLocked refreshes members, chat and connections of the active
// session. Must be called with steamMu held.
func pollLobbyLocked() []func() {
	s := activeSession
	if s == nil || s.lobby == 0 {
		return nil
	}
	var deliver []func()
	deliver = append(deliver, s.pollMembersLocked()...)
	deliver = append(deliver, s.pollChatLocked()...)
	deliver = append(deliver, s.pollConnectionsLocked()...)
	return deliver
}

// pollMembersLocked diffs the polled member list against the last one and
// keeps the opponent connection alive.
func (s *steamRaceSession) pollMembersLocked() []func() {
	if s.lobby == 0 {
		return nil
	}
	// A lobby reused for another game mode is not a race room any more.
	if mode := fnGetLobbyData(steamInterfaces.matchmaking, s.lobby, lobbyKeyMode); mode != "" && mode != lobbyModeRace {
		fnLeaveLobby(steamInterfaces.matchmaking, s.lobby)
		return s.resetLobbyLocked()
	}

	oldOpponent, oldOpponentID := s.opponent, s.opponentID
	changed, _, left := s.members.update(s.readMembersLocked())
	for _, id := range left {
		if id == steamIdentity.SteamID {
			return s.resetLobbyLocked()
		}
	}
	s.refreshOpponentLocked()

	var deliver []func()
	switch {
	case oldOpponentID != 0 && s.opponentID == 0:
		deliver = append(deliver, s.emitLocked(ports.RaceEvent{Kind: ports.RaceOpponentLeft, Room: s.code, Opponent: oldOpponent})...)
		deliver = append(deliver, s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: s.code})...)
	case s.opponentID != 0 && (changed || s.opponent != oldOpponent):
		deliver = append(deliver, s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: s.code, Opponent: s.opponent})...)
	case changed:
		deliver = append(deliver, s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: s.code})...)
	}

	// Keep a P2P connection to the opponent alive (first attempt and after a
	// dropped connection).
	if s.opponentID != 0 {
		if _, ok := s.connByPeer[s.opponentID]; !ok {
			s.connectToLocked(s.opponentID)
		}
	}
	return deliver
}

// pollChatLocked retrieves the lobby chat entries queued by LobbyChatMsg_t.
func (s *steamRaceSession) pollChatLocked() []func() {
	if s.lobby == 0 || len(s.chatQueue) == 0 {
		return nil
	}
	mm := steamInterfaces.matchmaking
	var deliver []func()
	buffer := make([]byte, 4096)
	for len(s.chatQueue) > 0 {
		chatID := s.chatQueue[0]
		s.chatQueue = s.chatQueue[1:]
		var sender uint64
		var entryType int32
		n := fnGetLobbyChatEntry(mm, s.lobby, chatID, &sender, unsafe.Pointer(&buffer[0]), int32(len(buffer)), &entryType)
		if n <= 0 || sender == steamIdentity.SteamID {
			continue
		}
		deliver = append(deliver, s.handlePacketLocked(buffer[:int(n)])...)
	}
	return deliver
}

// pollConnectionsLocked polls GetConnectionInfo for every tracked connection
// and reacts to state transitions.
func (s *steamRaceSession) pollConnectionsLocked() []func() {
	var deliver []func()
	for conn := range s.conns {
		var info steamNetConnectionInfo
		if !fnGetConnectionInfo(steamInterfaces.sockets, conn, &info) {
			// The handle is no longer known to the SDK.
			s.dropConnLocked(conn, true)
			continue
		}
		state := info.State
		prev, seen := s.connState[conn]
		if seen && prev == state {
			continue
		}
		s.connState[conn] = state
		switch {
		case state == connStateConnected:
			peer := s.conns[conn]
			if other, ok := s.connByPeer[peer]; ok && other != conn {
				s.dropConnLocked(other, true)
			}
			s.connByPeer[peer] = conn
			deliver = append(deliver, s.maybeStartLocked()...)
		case connStateTerminal(state):
			s.dropConnLocked(conn, true)
			if len(s.conns) == 0 && !s.racing {
				deliver = append(deliver, s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: s.code, Opponent: s.opponent})...)
			}
		}
	}
	return deliver
}

// connStateTerminal reports states after which a connection handle is dead.
func connStateTerminal(state int32) bool {
	return state <= connStateNone || state == connStateClosedByPeer || state == connStateProblemDetectedLocal
}

// ---------------------------------------------------------------------------
// P2P connections
// ---------------------------------------------------------------------------

// ensureListenSocketLocked creates the shared P2P listen socket once.
func ensureListenSocketLocked() {
	if listenSocket != 0 {
		return
	}
	listenSocket = fnCreateListenSocketP2P(steamInterfaces.sockets, 0, 0, 0)
}

// connectToLocked opens a P2P connection to one lobby member.
func (s *steamRaceSession) connectToLocked(peer uint64) {
	if peer == 0 || peer == steamIdentity.SteamID {
		return
	}
	if _, ok := s.connByPeer[peer]; ok {
		return
	}
	ensureListenSocketLocked()

	var identity steamNetworkingIdentity
	identity.setSteamID(peer)
	conn := fnConnectP2P(steamInterfaces.sockets, &identity, 0, 0, 0)
	if conn == 0 {
		return
	}
	s.trackConnLocked(conn, peer)
}

// trackConnLocked remembers a connection handle and its peer.
func (s *steamRaceSession) trackConnLocked(conn uint32, peer uint64) {
	if _, ok := s.conns[conn]; !ok {
		s.conns[conn] = peer
		connSessions[conn] = s
	}
	if _, ok := s.connByPeer[peer]; !ok {
		s.connByPeer[peer] = conn
	}
}

// dropConnLocked forgets a connection, optionally closing the handle.
func (s *steamRaceSession) dropConnLocked(conn uint32, closeHandle bool) {
	peer := s.conns[conn]
	delete(s.conns, conn)
	delete(s.connState, conn)
	delete(connSessions, conn)
	if peer != 0 && s.connByPeer[peer] == conn {
		delete(s.connByPeer, peer)
	}
	if closeHandle {
		fnCloseConnection(steamInterfaces.sockets, conn, 1000, "", false)
	}
}

// sendToConnection sends one reliable packet on a connection.
func sendToConnection(conn uint32, payload []byte) bool {
	if len(payload) == 0 {
		return false
	}
	var messageNumber int64
	result := fnSendMessageToConnection(
		steamInterfaces.sockets,
		conn,
		unsafe.Pointer(&payload[0]),
		uint32(len(payload)),
		sendReliable,
		&messageNumber,
	)
	return result == sendResultOK
}

// broadcastLocked sends a packet to every connected peer, falling back to
// lobby chat when no P2P connection exists yet.
func (s *steamRaceSession) broadcastLocked(payload []byte) {
	if len(payload) == 0 {
		return
	}
	sent := false
	for conn := range s.conns {
		if sendToConnection(conn, payload) {
			sent = true
		}
	}
	if !sent && s.lobby != 0 {
		fnSendLobbyChatMsg(steamInterfaces.matchmaking, s.lobby, unsafe.Pointer(&payload[0]), int32(len(payload)))
	}
}

// releaseFuncs caches the purego wrappers for SteamNetworkingMessage_t's
// m_pfnRelease (the same C function for every message). Guarded by steamMu.
var releaseFuncs = map[uintptr]func(*steamNetworkingMessage){}

// releaseMessage calls the message's m_pfnRelease.
func releaseMessage(msg *steamNetworkingMessage) {
	if msg.PfnRelease == 0 {
		return
	}
	fn, ok := releaseFuncs[msg.PfnRelease]
	if !ok {
		purego.RegisterFunc(&fn, msg.PfnRelease)
		releaseFuncs[msg.PfnRelease] = fn
	}
	fn(msg)
}

// drainNetworkLocked receives queued messages on every tracked connection.
func drainNetworkLocked() []func() {
	var deliver []func()
	for conn := range connSessions {
		var pointers [8]uintptr
		count := int(fnReceiveMessagesOnConnection(steamInterfaces.sockets, conn, &pointers[0], int32(len(pointers))))
		for i := 0; i < count && i < len(pointers); i++ {
			if pointers[i] == 0 {
				continue
			}
			msg := (*steamNetworkingMessage)(*(*unsafe.Pointer)(unsafe.Pointer(&pointers[i])))
			data := make([]byte, int(msg.Size))
			if msg.Size > 0 && msg.Data != nil {
				copy(data, unsafe.Slice((*byte)(msg.Data), int(msg.Size)))
			}
			releaseMessage(msg)
			if s := connSessions[conn]; s != nil {
				deliver = append(deliver, s.handlePacketLocked(data)...)
			}
		}
	}
	return deliver
}

// handleConnStatusLocked consumes SteamNetConnectionStatusChangedCallback_t.
// Incoming connection handles only exist here, so this callback is required;
// the state transitions themselves are polled afterwards.
func handleConnStatusLocked(e *steamNetConnectionStatusChanged) []func() {
	s := activeSession
	if s == nil || e.Conn == 0 {
		return nil
	}
	info := &e.Info
	state := info.State

	// Only incoming connections (received on the listen socket) may be
	// accepted; outgoing ones are already accepted by the SDK.
	if state == connStateConnecting && info.ListenSocket != 0 {
		fnAcceptConnection(steamInterfaces.sockets, e.Conn)
	}

	peer := info.IdentityRemote.steamID()
	if peer == 0 || peer == steamIdentity.SteamID {
		if connStateTerminal(state) {
			s.dropConnLocked(e.Conn, true)
		}
		return nil
	}
	switch {
	case state == connStateConnecting || state == connStateFindingRoute || state == connStateConnected:
		// Only remember the handle here; pollConnectionsLocked reacts to the
		// state transitions so no transition is missed.
		s.trackConnLocked(e.Conn, peer)
	case connStateTerminal(state):
		s.dropConnLocked(e.Conn, true)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Lobby callbacks
// ---------------------------------------------------------------------------

func handleLobbyEnterLocked(e *lobbyEnter) []func() {
	s := activeSession
	if s == nil {
		return nil
	}
	return s.enterLobbyResultLocked(e.LobbyID, e.EnterResponse)
}

func handleLobbyCreatedLocked(e *lobbyCreated) []func() {
	s := activeSession
	if s == nil || e.Result != resultOK || e.Lobby == 0 {
		return nil
	}
	return s.enterLobbyLocked(e.Lobby)
}

func handleLobbyDataUpdateLocked(e *lobbyDataUpdate) []func() {
	s := activeSession
	if s == nil || e.LobbyID != s.lobby || e.Success == 0 {
		return nil
	}
	// Lobby or member metadata changed: refresh members now instead of
	// waiting for the next tick. The poll only emits events on changes.
	return s.pollMembersLocked()
}

func handleLobbyChatUpdateLocked(e *lobbyChatUpdate) []func() {
	s := activeSession
	if s == nil || e.LobbyID != s.lobby {
		return nil
	}
	removed := e.StateChange&(chatMemberLeft|chatMemberDisconnected|chatMemberKicked|chatMemberBanned) != 0
	if e.UserChanged == steamIdentity.SteamID && removed {
		return s.resetLobbyLocked()
	}
	return s.pollMembersLocked()
}

func handleLobbyChatMsgLocked(e *lobbyChatMsg) []func() {
	s := activeSession
	if s == nil || e.LobbyID != s.lobby || e.UserID == steamIdentity.SteamID {
		return nil
	}
	s.chatQueue = append(s.chatQueue, int32(e.ChatID))
	return nil
}

// resetLobbyLocked drops the lobby after leaving or being removed from it.
func (s *steamRaceSession) resetLobbyLocked() []func() {
	s.closePeerLocked()
	s.lobby = 0
	s.code = ""
	s.opponent = ""
	s.opponentID = 0
	s.members = memberSet{}
	s.chatQueue = nil
	s.racing = false
	return s.emitLocked(ports.RaceEvent{Kind: ports.RaceWaiting, Room: ""})
}

// ---------------------------------------------------------------------------
// Race flow
// ---------------------------------------------------------------------------

// Progress sends the player's typed count and WPM to the opponent.
func (s *steamRaceSession) Progress(typed int, wpm float64) {
	steamMu.Lock()
	deliver := s.progressLocked(typed, wpm)
	s.deliver(deliver)
}

func (s *steamRaceSession) progressLocked(typed int, wpm float64) []func() {
	if !s.racing || s.finished {
		return nil
	}
	s.selfProgress = typed
	s.selfWPM = wpm
	s.broadcastLocked(encodeProgress(typed, wpm))
	return nil
}

// Finish reports that the player completed the target and wins the race.
func (s *steamRaceSession) Finish(wpm float64) {
	steamMu.Lock()
	deliver := s.finishLocked(wpm)
	s.deliver(deliver)
}

func (s *steamRaceSession) finishLocked(wpm float64) []func() {
	if !s.racing || s.finished {
		return nil
	}
	s.finished = true
	s.selfWPM = wpm
	s.racing = false
	s.broadcastLocked(encodeFinish(wpm))
	return s.emitLocked(ports.RaceEvent{
		Kind:             ports.RaceFinished,
		Room:             s.code,
		Opponent:         s.opponent,
		SelfProgress:     s.selfProgress,
		OpponentProgress: s.oppProgress,
		SelfWPM:          wpm,
		OpponentWPM:      s.oppWPM,
		Winner:           s.name,
		SelfWon:          true,
	})
}

// Rematch votes for another race. The host starts it when both voted.
func (s *steamRaceSession) Rematch() {
	steamMu.Lock()
	deliver := s.rematchLocked()
	s.deliver(deliver)
}

func (s *steamRaceSession) rematchLocked() []func() {
	if s.racing || s.lobby == 0 {
		return nil
	}
	s.rematch = true
	s.broadcastLocked([]byte{packetRematch})
	if s.oppRematch && s.isHostLocked() {
		return s.startRaceLocked()
	}
	return nil
}

// Leave closes the connections and the lobby.
func (s *steamRaceSession) Leave() {
	steamMu.Lock()
	deliver := s.leaveLocked()
	s.deliver(deliver)
}

func (s *steamRaceSession) leaveLocked() []func() {
	if s.left {
		return nil
	}
	s.left = true
	if s.lobby != 0 {
		s.broadcastLocked([]byte{packetLeave})
		fnLeaveLobby(steamInterfaces.matchmaking, s.lobby)
	}
	for conn := range s.conns {
		fnCloseConnection(steamInterfaces.sockets, conn, 1000, "", false)
		delete(connSessions, conn)
	}
	s.conns = map[uint32]uint64{}
	s.connByPeer = map[uint64]uint32{}
	s.connState = map[uint32]int32{}
	s.lobby = 0
	s.racing = false
	if activeSession == s {
		activeSession = nil
	}
	return nil
}

// isHostLocked reports whether this player owns the lobby.
func (s *steamRaceSession) isHostLocked() bool {
	if s.lobby == 0 {
		return false
	}
	return fnGetLobbyOwner(steamInterfaces.matchmaking, s.lobby) == steamIdentity.SteamID
}

// closePeerLocked drops all P2P connections of this session.
func (s *steamRaceSession) closePeerLocked() {
	for conn := range s.conns {
		fnCloseConnection(steamInterfaces.sockets, conn, 1000, "", false)
		delete(connSessions, conn)
	}
	s.conns = map[uint32]uint64{}
	s.connByPeer = map[uint64]uint32{}
	s.connState = map[uint32]int32{}
	s.racing = false
}

// handlePacketLocked folds one network packet into the race.
func (s *steamRaceSession) handlePacketLocked(data []byte) []func() {
	if len(data) < 1 {
		return nil
	}
	switch data[0] {
	case packetStart:
		target, startAt, ok := decodeStart(data)
		if !ok {
			return nil
		}
		s.target = target
		s.startAt = startAt
		s.racing = true
		s.finished = false
		s.selfProgress, s.selfWPM = 0, 0
		s.oppProgress, s.oppWPM = 0, 0
		s.rematch, s.oppRematch = false, false
		return s.emitLocked(ports.RaceEvent{
			Kind:     ports.RaceStarted,
			Room:     s.code,
			Opponent: s.opponent,
			Target:   target,
			StartAt:  startAt,
		})
	case packetProgress:
		typed, wpm, ok := decodeProgress(data)
		if !ok || !s.racing {
			return nil
		}
		s.oppProgress, s.oppWPM = typed, wpm
		return s.emitLocked(ports.RaceEvent{
			Kind:             ports.RaceProgress,
			Room:             s.code,
			Opponent:         s.opponent,
			SelfProgress:     s.selfProgress,
			OpponentProgress: typed,
			SelfWPM:          s.selfWPM,
			OpponentWPM:      wpm,
		})
	case packetFinish:
		wpm, ok := decodeFinish(data)
		if !ok || !s.racing {
			return nil
		}
		s.oppWPM = wpm
		s.racing = false
		return s.emitLocked(ports.RaceEvent{
			Kind:             ports.RaceFinished,
			Room:             s.code,
			Opponent:         s.opponent,
			SelfProgress:     s.selfProgress,
			OpponentProgress: s.oppProgress,
			SelfWPM:          s.selfWPM,
			OpponentWPM:      wpm,
			Winner:           s.opponent,
			SelfWon:          false,
		})
	case packetRematch:
		s.oppRematch = true
		if s.rematch && s.isHostLocked() {
			return s.startRaceLocked()
		}
	case packetLeave:
		s.closePeerLocked()
		return s.emitLocked(
			ports.RaceEvent{Kind: ports.RaceOpponentLeft, Room: s.code, Opponent: s.opponent},
			ports.RaceEvent{Kind: ports.RaceWaiting, Room: s.code},
		)
	}
	return nil
}

// connectedCountLocked counts P2P connections that finished connecting.
func (s *steamRaceSession) connectedCountLocked() int {
	n := 0
	for conn := range s.conns {
		if s.connState[conn] == connStateConnected {
			n++
		}
	}
	return n
}

// startRaceLocked makes the shared target and tells both players to start.
// Only the lobby owner calls it, so both sides race the same words.
func (s *steamRaceSession) startRaceLocked() []func() {
	if s.racing || s.lobby == 0 || s.newTarget == nil || !s.isHostLocked() {
		return nil
	}
	if s.connectedCountLocked() == 0 {
		return nil // wait for the P2P connection
	}
	s.target = s.newTarget()
	s.startAt = time.Now().Add(ports.RaceCountdown)
	s.racing = true
	s.finished = false
	s.selfProgress, s.selfWPM = 0, 0
	s.oppProgress, s.oppWPM = 0, 0
	s.rematch, s.oppRematch = false, false
	s.broadcastLocked(encodeStart(s.target, s.startAt))
	return s.emitLocked(ports.RaceEvent{
		Kind:     ports.RaceStarted,
		Room:     s.code,
		Opponent: s.opponent,
		Target:   s.target,
		StartAt:  s.startAt,
	})
}

// maybeStartLocked starts the race from the host once the peer is connected.
func (s *steamRaceSession) maybeStartLocked() []func() {
	if s.racing || s.connectedCountLocked() == 0 {
		return nil
	}
	if s.isHostLocked() {
		return s.startRaceLocked()
	}
	return nil
}
