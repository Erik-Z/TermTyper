// Package steam is the Steamworks backend adapter for the desktop client.
//
// The package always builds: without the Steamworks SDK it degrades to an
// offline identity and a single-player race session, so the desktop client
// compiles and runs outside Steam. The real Steamworks implementation lives in
// steam_works.go behind the "steam" build tag (Windows, pure Go); see
// README.md.
package steam

import (
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
)

// DevAppID is Spacewar, the public test app every Steamworks developer can
// use. Put it in steam_appid.txt for local development.
const DevAppID uint32 = 480

// CallbackInterval is how often the caller should pump Steam callbacks.
const CallbackInterval = 50 * time.Millisecond

// Identity is the local player as Steam knows them. SteamID is the 64-bit
// SteamID (CSteamID); zero means Steam is not running.
type Identity struct {
	SteamID uint64
	Name    string
}

// ErrSteamUnavailable is returned by Init when the Steamworks SDK is not part
// of the build or the Steam client is not running. Callers may ignore it and
// keep playing offline.
var ErrSteamUnavailable = errors.New("steam: Steam client unavailable, running offline")

// offlineIdentity is the identity of every build that is not talking to Steam.
var offlineIdentity = Identity{Name: "Player"}

// backendHooks are the parts of the adapter that the SDK-backed build
// replaces. identity.go has no build tag, so the offline implementation must
// always exist; steam_works.go swaps these in its init when it is compiled.
type backendHooks struct {
	init         func() (Identity, error)
	shutdown     func()
	available    func() bool
	runCallbacks func()
}

var hooks = backendHooks{
	init:         func() (Identity, error) { return offlineIdentity, ErrSteamUnavailable },
	shutdown:     func() {},
	available:    func() bool { return false },
	runCallbacks: func() {},
}

// Init starts Steamworks and returns the local player. Without the SDK it
// returns the offline identity and ErrSteamUnavailable, which the caller may
// ignore. Init is idempotent.
func Init() (Identity, error) { return hooks.init() }

// Shutdown releases Steamworks. It is safe to call without a successful Init.
func Shutdown() { hooks.shutdown() }

// Available reports whether Steamworks is initialized and Steam is running.
func Available() bool { return hooks.available() }

// RunCallbacks dispatches queued Steam callbacks (lobby updates, P2P
// connection state, async results). It is a no-op without the SDK.
func RunCallbacks() { hooks.runCallbacks() }

// TickMsg is delivered once per callback pump.
type TickMsg time.Time

// Tick returns a Bubble Tea command that pumps Steam callbacks once and
// reports TickMsg. Re-issue it on TickMsg to keep the pump running:
//
//	case steam.TickMsg:
//		return m, steam.Tick()
func Tick() tea.Cmd {
	return tea.Tick(CallbackInterval, func(t time.Time) tea.Msg {
		RunCallbacks()
		return TickMsg(t)
	})
}
