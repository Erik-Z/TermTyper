//go:build steam && windows

// Steamworks-backed implementation of the Steam adapter.
//
// # Build requirements
//
// This file is compiled only with the "steam" build tag on Windows:
//
//	go build -tags steam ./cmd/steam-client
//
// It is pure Go: no cgo and no C compiler are needed. It combines
// github.com/hajimehoshi/go-steamworks (init, identity, friends, remote
// storage, achievements, manual callback dispatch) with flat C API calls made
// through github.com/ebitengine/purego (matchmaking, networking sockets,
// leaderboards); see steam_api.go for the bindings and layouts.
//
// At run time steam_api64.dll must be next to the executable (the repo root
// for local runs) and steam_appid.txt must contain 480 (Spacewar, the public
// test app) while developing. The interface versions bound are the ones of
// the SDK vendored in third_party/steamworks.
//
// The package intentionally does not import internal/backend/ssh: the Steam
// player pool is separate from the SSH server pool.
//
// # Layout
//
// Identity, Steam Cloud and achievements go through go-steamworks. Everything
// else - leaderboards, lobbies and P2P networking - goes through purego
// against steam_api64.dll.
//
// Callbacks are pumped with go-steamworks' manual dispatch (RunCallbacks and
// the ManualDispatch functions must not be mixed). Async results are matched
// by polling SteamAPI_ManualDispatch_GetAPICallResult, and lobby/connection
// state is polled every tick. The only callback-queue payloads that drive
// state directly are the ones Steam cannot deliver any other way (lobby chat
// message IDs and incoming P2P connection handles). Lobby and network packets
// reach the game session through the notify callback of ports.Multiplayer,
// which the caller feeds into Bubble Tea with program.Send.
package steam

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/hajimehoshi/go-steamworks"
)

func init() {
	hooks = backendHooks{
		init:         steamInit,
		shutdown:     steamShutdown,
		available:    func() bool { return steamReady.Load() },
		runCallbacks: pumpCallbacks,
	}
}

var (
	steamReady    atomic.Bool
	steamMu       sync.Mutex // serializes every Steam API call and the adapter state below
	steamPipe     steamworks.HSteamPipe
	steamIdentity Identity
)

// ---------------------------------------------------------------------------
// Identity and callback pump
// ---------------------------------------------------------------------------

// steamInit starts Steamworks and returns the local player. It is idempotent.
func steamInit() (Identity, error) {
	steamMu.Lock()
	defer steamMu.Unlock()

	if steamReady.Load() {
		return steamIdentity, nil
	}
	if err := steamworks.Init(); err != nil {
		return offlineIdentity, fmt.Errorf("steam: init: %w", err)
	}
	// Manual dispatch replaces RunCallbacks for the rest of the process.
	steamworks.ManualDispatch_Init()
	steamPipe = steamworks.GetHSteamPipe()

	if err := bindSteamAPI(); err != nil {
		if fnSteamAPIShutdown != nil {
			fnSteamAPIShutdown()
		}
		unbindSteamAPI()
		steamPipe = 0
		return offlineIdentity, err
	}

	steamIdentity = Identity{
		SteamID: uint64(steamworks.SteamUser().GetSteamID()),
		Name:    steamworks.SteamFriends().GetPersonaName(),
	}
	if steamIdentity.Name == "" {
		steamIdentity.Name = "Player"
	}
	steamReady.Store(true)
	return steamIdentity, nil
}

// steamShutdown releases Steamworks.
func steamShutdown() {
	steamMu.Lock()
	defer steamMu.Unlock()

	if !steamReady.Swap(false) {
		return
	}
	shutdownAdapterLocked()
	if fnSteamAPIShutdown != nil {
		fnSteamAPIShutdown()
	}
	// SteamAPI_Shutdown invalidates every interface pointer; bindSteamAPI
	// fetches new ones on the next Init.
	steamInterfaces = struct {
		matchmaking uintptr
		sockets     uintptr
		userStats   uintptr
	}{}
	steamPipe = 0
	steamIdentity = Identity{}
}

// pumpCallbacks dispatches queued Steam callbacks, async results and network
// messages. All Steam calls and adapter state run under steamMu; the notify
// callbacks are collected and delivered after the lock is released so a
// notify handler can safely call back into the adapter.
func pumpCallbacks() {
	if !steamReady.Load() {
		return
	}

	steamMu.Lock()
	// steamShutdown may have run between the check above and the lock.
	if !steamReady.Load() {
		steamMu.Unlock()
		return
	}
	steamworks.ManualDispatch_RunFrame(steamPipe)
	var deliver []func()
	var msg steamworks.CallbackMsg
	for steamworks.ManualDispatch_GetNextCallback(steamPipe, &msg) {
		deliver = append(deliver, handleCallbackLocked(msg)...)
		// SteamAPICallCompleted_t results are safe to poll while their
		// callback is still queued, before FreeLastCallback.
		deliver = append(deliver, pollCallResultsLocked()...)
		steamworks.ManualDispatch_FreeLastCallback(steamPipe)
	}
	deliver = append(deliver, pollLobbyLocked()...)
	deliver = append(deliver, drainNetworkLocked()...)
	steamMu.Unlock()

	runAll(deliver)
}

func runAll(fns []func()) {
	for _, fn := range fns {
		fn()
	}
}

// ---------------------------------------------------------------------------
// Async call results
// ---------------------------------------------------------------------------

// pendingCalls maps a SteamAPICall_t to the code that polls and applies its
// result. Entries are guarded by steamMu.
var pendingCalls = map[uint64]*pendingCall{}

type pendingCall struct {
	// poll returns delivery closures and true once the result was consumed.
	poll func() ([]func(), bool)
}

// registerCallResult remembers an async Steam call and how to decode its
// result. It must be called with steamMu held.
func registerCallResult[T any](call uint64, callbackID int32, apply func(T, bool) []func()) {
	if call == 0 {
		return
	}
	pendingCalls[call] = &pendingCall{
		poll: func() ([]func(), bool) {
			var result T
			failed := false
			if !fnManualDispatchGetAPICallResult(
				int32(steamPipe),
				call,
				unsafe.Pointer(&result),
				int32(unsafe.Sizeof(result)),
				callbackID,
				&failed,
			) {
				return nil, false
			}
			return apply(result, failed), true
		},
	}
}

// pollCallResultsLocked tries every pending call. SteamAPICallCompleted
// delivers results while the callback queue is being drained, so this is
// called inside that loop. Must be called with steamMu held.
func pollCallResultsLocked() []func() {
	var deliver []func()
	for call, pending := range pendingCalls {
		if events, done := pending.poll(); done {
			delete(pendingCalls, call)
			deliver = append(deliver, events...)
		}
	}
	return deliver
}

// ---------------------------------------------------------------------------
// Callback IDs (steam_api_internal.h k_iSteam*Callbacks + offset)
// ---------------------------------------------------------------------------

const (
	// k_iSteamMatchmakingCallbacks = 500
	cbLobbyEnter      = 504
	cbLobbyDataUpdate = 505
	cbLobbyChatUpdate = 506
	cbLobbyChatMsg    = 507
	cbLobbyMatchList  = 510
	cbLobbyCreated    = 513
	// k_iSteamUtilsCallbacks = 700
	cbSteamAPICallCompleted = 703
	// k_iSteamUserStatsCallbacks = 1100
	cbLeaderboardFindResult       = 1104
	cbLeaderboardScoresDownloaded = 1105
	cbLeaderboardScoreUploaded    = 1106
	// k_iSteamNetworkingSocketsCallbacks = 1220
	cbNetConnectionStatusChanged = 1221
)

// handleCallbackLocked routes one dispatched callback. Must be called with
// steamMu held; returns delivery closures. Payload sizes are checked against
// the Go mirror of the C struct before casting.
func handleCallbackLocked(msg steamworks.CallbackMsg) []func() {
	switch msg.CallbackID {
	case cbLobbyEnter:
		if msg.ParamSize < int32(unsafe.Sizeof(lobbyEnter{})) {
			return nil
		}
		return handleLobbyEnterLocked((*lobbyEnter)(msg.Param))
	case cbLobbyDataUpdate:
		if msg.ParamSize < int32(unsafe.Sizeof(lobbyDataUpdate{})) {
			return nil
		}
		return handleLobbyDataUpdateLocked((*lobbyDataUpdate)(msg.Param))
	case cbLobbyChatUpdate:
		if msg.ParamSize < int32(unsafe.Sizeof(lobbyChatUpdate{})) {
			return nil
		}
		return handleLobbyChatUpdateLocked((*lobbyChatUpdate)(msg.Param))
	case cbLobbyChatMsg:
		if msg.ParamSize < int32(unsafe.Sizeof(lobbyChatMsg{})) {
			return nil
		}
		return handleLobbyChatMsgLocked((*lobbyChatMsg)(msg.Param))
	case cbNetConnectionStatusChanged:
		if msg.ParamSize < int32(unsafe.Sizeof(steamNetConnectionStatusChanged{})) {
			return nil
		}
		return handleConnStatusLocked((*steamNetConnectionStatusChanged)(msg.Param))
	case cbLobbyCreated:
		if msg.ParamSize < int32(unsafe.Sizeof(lobbyCreated{})) {
			return nil
		}
		return handleLobbyCreatedLocked((*lobbyCreated)(msg.Param))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Steam Cloud (ISteamRemoteStorage via go-steamworks)
// ---------------------------------------------------------------------------

// Cloud mirrors one local file to Steam Cloud. Use Pull before opening the
// sqlite database and Push after closing (or checkpointing) it: SQLite files
// must not be copied while a connection may still write to them.
type Cloud struct {
	File string
}

// NewCloud returns a Cloud sync for the given file name.
func NewCloud(file string) *Cloud { return &Cloud{File: file} }

// Pull copies the Steam Cloud copy of the file over the local one. It does
// nothing when there is no remote copy.
func (c *Cloud) Pull() error {
	if !Available() {
		return ErrSteamUnavailable
	}
	storage := steamworks.SteamRemoteStorage()
	size := storage.GetFileSize(c.File)
	if size <= 0 {
		return nil
	}
	data := make([]byte, int(size))
	n := storage.FileRead(c.File, data)
	if n <= 0 {
		return fmt.Errorf("steam: cloud read of %q failed", c.File)
	}
	return os.WriteFile(c.File, data[:n], 0o644)
}

// Push uploads the local file to Steam Cloud.
func (c *Cloud) Push() error {
	if !Available() {
		return ErrSteamUnavailable
	}
	data, err := os.ReadFile(c.File)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	if !steamworks.SteamRemoteStorage().FileWrite(c.File, data) {
		return fmt.Errorf("steam: cloud write of %q failed", c.File)
	}
	return nil
}

// Sync pulls the remote copy and then pushes the local one back.
func (c *Cloud) Sync() error {
	if err := c.Pull(); err != nil {
		return err
	}
	return c.Push()
}

// ---------------------------------------------------------------------------
// Achievements (ISteamUserStats via go-steamworks)
// ---------------------------------------------------------------------------

// UnlockAchievement sets an achievement and stores the stats.
func UnlockAchievement(name string) error {
	if !Available() {
		return ErrSteamUnavailable
	}
	steamMu.Lock()
	defer steamMu.Unlock()

	stats := steamworks.SteamUserStats()
	if !stats.SetAchievement(name) {
		return fmt.Errorf("steam: SetAchievement(%q) failed", name)
	}
	if !stats.StoreStats() {
		return fmt.Errorf("steam: StoreStats failed")
	}
	return nil
}

// AchievementUnlocked reports whether an achievement is already unlocked.
func AchievementUnlocked(name string) (bool, error) {
	if !Available() {
		return false, ErrSteamUnavailable
	}
	steamMu.Lock()
	defer steamMu.Unlock()

	achieved, ok := steamworks.SteamUserStats().GetAchievement(name)
	if !ok {
		return false, fmt.Errorf("steam: GetAchievement(%q) failed", name)
	}
	return achieved, nil
}

// ClearAchievement locks an achievement again. Only useful in development.
func ClearAchievement(name string) error {
	if !Available() {
		return ErrSteamUnavailable
	}
	steamMu.Lock()
	defer steamMu.Unlock()

	stats := steamworks.SteamUserStats()
	if !stats.ClearAchievement(name) {
		return fmt.Errorf("steam: ClearAchievement(%q) failed", name)
	}
	if !stats.StoreStats() {
		return fmt.Errorf("steam: StoreStats failed")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Multiplayer session state shared by the bindings
// ---------------------------------------------------------------------------

// activeSession is the race session Steam callbacks are routed to. The
// desktop client runs one race at a time; a newer Join replaces the old one.
var activeSession *steamRaceSession

// connSessions maps a P2P connection handle to its race session.
var connSessions = map[uint32]*steamRaceSession{}

// listenSocket is the P2P listen socket, shared by all sessions.
var listenSocket uint32

// shutdownAdapterLocked tears down everything before SteamAPI_Shutdown.
func shutdownAdapterLocked() {
	if activeSession != nil {
		activeSession.leaveLocked()
		activeSession = nil
	}
	if listenSocket != 0 {
		fnCloseListenSocket(steamInterfaces.sockets, listenSocket)
		listenSocket = 0
	}
	connSessions = map[uint32]*steamRaceSession{}
	pendingCalls = map[uint64]*pendingCall{}
}
