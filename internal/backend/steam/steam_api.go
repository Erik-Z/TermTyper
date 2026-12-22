//go:build steam && windows

package steam

// Pure-Go Steamworks bindings.
//
// go-steamworks covers init, identity, friends, remote storage, achievements
// and the manual callback dispatch. Matchmaking, networking sockets and
// leaderboards are not exposed by it, so this file binds the flat C API of
// steam_api64.dll with github.com/ebitengine/purego. No cgo and no C compiler
// are involved.
//
// purego v0.11.3 has no Dlopen on Windows, so the DLL is opened with the
// standard library's syscall.LoadLibrary (exactly what go-steamworks does)
// and the symbols are bound with purego.RegisterLibFunc.
//
// Every struct layout below is transcribed from the SDK headers vendored in
// third_party/steamworks/steam/. On Windows the SDK sets
// VALVE_CALLBACK_PACK_LARGE (steamclientpublic.h), i.e. #pragma pack(push, 8),
// so the natural Go layout matches the C one field for field; the sizes are
// asserted at compile time against the header constants.

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Opaque Steam handles. Steam passes them by value; the SDK headers define
// them as integer typedefs (steamclientpublic.h / isteamnetworkingsockets.h).
type (
	cSteamID                uint64   // CSteamID, steamclientpublic.h
	steamAPICall            uint64   // SteamAPICall_t, steam_api_common.h
	steamLeaderboard        uint64   // SteamLeaderboard_t, isteamuserstats.h
	steamLeaderboardEntries uint64   // SteamLeaderboardEntries_t, isteamuserstats.h
	hSteamNetConnection     = uint32 // HSteamNetConnection, steamnetworkingtypes.h:68
	hSteamListenSocket      = uint32 // HSteamListenSocket, steamnetworkingtypes.h
)

// Steam interface pointers. The flat accessors return them once after Init;
// they stay valid until SteamAPI_Shutdown.
var steamInterfaces struct {
	matchmaking uintptr
	sockets     uintptr
	userStats   uintptr
}

// steamLib is the steam_api64.dll handle from syscall.LoadLibrary. It stays
// loaded for the life of the process unless binding fails, like
// go-steamworks' own handle.
var steamLib uintptr

// Flat API function pointers, filled in by bindSteamAPI.
var (
	fnSteamMatchmaking       func() uintptr
	fnSteamNetworkingSockets func() uintptr
	fnSteamUserStats         func() uintptr

	fnCreateLobby                             func(self uintptr, lobbyType int32, maxMembers int32) uint64
	fnJoinLobby                               func(self uintptr, lobby uint64) uint64
	fnLeaveLobby                              func(self uintptr, lobby uint64)
	fnGetNumLobbyMembers                      func(self uintptr, lobby uint64) int32
	fnGetLobbyMemberByIndex                   func(self uintptr, lobby uint64, member int32) uint64
	fnGetLobbyData                            func(self uintptr, lobby uint64, key string) string
	fnSetLobbyData                            func(self uintptr, lobby uint64, key string, value string) bool
	fnGetLobbyMemberData                      func(self uintptr, lobby uint64, member uint64, key string) string
	fnSetLobbyMemberData                      func(self uintptr, lobby uint64, key string, value string)
	fnGetLobbyOwner                           func(self uintptr, lobby uint64) uint64
	fnRequestLobbyList                        func(self uintptr) uint64
	fnAddRequestLobbyListStringFilter         func(self uintptr, key string, value string, comparison int32)
	fnAddRequestLobbyListFilterSlotsAvailable func(self uintptr, slots int32)
	fnGetLobbyByIndex                         func(self uintptr, index int32) uint64
	fnSendLobbyChatMsg                        func(self uintptr, lobby uint64, data unsafe.Pointer, size int32) bool
	fnGetLobbyChatEntry                       func(self uintptr, lobby uint64, chatID int32, sender *uint64, data unsafe.Pointer, dataLen int32, entryType *int32) int32
	fnSetLobbyJoinable                        func(self uintptr, lobby uint64, joinable bool) bool

	fnFindOrCreateLeaderboard       func(self uintptr, name string, sortMethod int32, displayType int32) uint64
	fnFindLeaderboard               func(self uintptr, name string) uint64
	fnUploadLeaderboardScore        func(self uintptr, leaderboard uint64, method int32, score int32, details *int32, detailCount int32) uint64
	fnDownloadLeaderboardEntries    func(self uintptr, leaderboard uint64, request int32, start int32, end int32) uint64
	fnGetDownloadedLeaderboardEntry func(self uintptr, entries uint64, index int32, entry *leaderboardEntry, details *int32, detailsMax int32) bool

	fnCreateListenSocketP2P       func(self uintptr, localVirtualPort int32, options int32, optionValues uintptr) uint32
	fnConnectP2P                  func(self uintptr, identityRemote *steamNetworkingIdentity, remoteVirtualPort int32, options int32, optionValues uintptr) uint32
	fnAcceptConnection            func(self uintptr, conn uint32) int32
	fnSendMessageToConnection     func(self uintptr, conn uint32, data unsafe.Pointer, size uint32, flags int32, outMessageNumber *int64) int32
	fnReceiveMessagesOnConnection func(self uintptr, conn uint32, outMessages *uintptr, maxMessages int32) int32
	fnCloseConnection             func(self uintptr, conn uint32, reason int32, debug string, enableLinger bool) bool
	fnCloseListenSocket           func(self uintptr, socket uint32) bool
	fnGetConnectionInfo           func(self uintptr, conn uint32, info *steamNetConnectionInfo) bool

	fnManualDispatchGetAPICallResult func(pipe int32, call uint64, result unsafe.Pointer, size int32, expected int32, failed *bool) bool
	fnSteamAPIShutdown               func()
)

// bindSteamAPI loads steam_api64.dll (once) and binds the flat API. It is
// called from steamInit after go-steamworks initialized Steam, so the DLL is
// already loaded; LoadLibrary just adds a reference. The interface pointers
// are fetched on every call because SteamAPI_Shutdown invalidates them. It
// returns an error instead of panicking when the DLL is an older SDK that
// lacks a symbol.
func bindSteamAPI() (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("steam: bind steam_api64.dll: %v", r)
		}
	}()

	if steamLib == 0 {
		lib, loadErr := syscall.LoadLibrary("steam_api64.dll")
		if loadErr != nil {
			return fmt.Errorf("steam: load steam_api64.dll: %w", loadErr)
		}
		steamLib = uintptr(lib)

		bind := func(fptr any, name string) { purego.RegisterLibFunc(fptr, steamLib, name) }

		// Lifecycle first: steamInit may need to shut Steam down again when a
		// later binding fails.
		bind(&fnSteamAPIShutdown, "SteamAPI_Shutdown")
		bind(&fnManualDispatchGetAPICallResult, "SteamAPI_ManualDispatch_GetAPICallResult")

		// Interface accessors (steam_api_flat.h). The versions are those of the
		// SDK vendored in third_party/steamworks; the shipped DLL exports them.
		bind(&fnSteamMatchmaking, "SteamAPI_SteamMatchmaking_v009")
		bind(&fnSteamNetworkingSockets, "SteamAPI_SteamNetworkingSockets_SteamAPI_v013")
		bind(&fnSteamUserStats, "SteamAPI_SteamUserStats_v013")

		// ISteamMatchmaking, isteammatchmaking.h.
		bind(&fnCreateLobby, "SteamAPI_ISteamMatchmaking_CreateLobby")
		bind(&fnJoinLobby, "SteamAPI_ISteamMatchmaking_JoinLobby")
		bind(&fnLeaveLobby, "SteamAPI_ISteamMatchmaking_LeaveLobby")
		bind(&fnGetNumLobbyMembers, "SteamAPI_ISteamMatchmaking_GetNumLobbyMembers")
		bind(&fnGetLobbyMemberByIndex, "SteamAPI_ISteamMatchmaking_GetLobbyMemberByIndex")
		bind(&fnGetLobbyData, "SteamAPI_ISteamMatchmaking_GetLobbyData")
		bind(&fnSetLobbyData, "SteamAPI_ISteamMatchmaking_SetLobbyData")
		bind(&fnGetLobbyMemberData, "SteamAPI_ISteamMatchmaking_GetLobbyMemberData")
		bind(&fnSetLobbyMemberData, "SteamAPI_ISteamMatchmaking_SetLobbyMemberData")
		bind(&fnGetLobbyOwner, "SteamAPI_ISteamMatchmaking_GetLobbyOwner")
		bind(&fnRequestLobbyList, "SteamAPI_ISteamMatchmaking_RequestLobbyList")
		bind(&fnAddRequestLobbyListStringFilter, "SteamAPI_ISteamMatchmaking_AddRequestLobbyListStringFilter")
		bind(&fnAddRequestLobbyListFilterSlotsAvailable, "SteamAPI_ISteamMatchmaking_AddRequestLobbyListFilterSlotsAvailable")
		bind(&fnGetLobbyByIndex, "SteamAPI_ISteamMatchmaking_GetLobbyByIndex")
		bind(&fnSendLobbyChatMsg, "SteamAPI_ISteamMatchmaking_SendLobbyChatMsg")
		bind(&fnGetLobbyChatEntry, "SteamAPI_ISteamMatchmaking_GetLobbyChatEntry")
		bind(&fnSetLobbyJoinable, "SteamAPI_ISteamMatchmaking_SetLobbyJoinable")

		// ISteamUserStats, isteamuserstats.h.
		bind(&fnFindOrCreateLeaderboard, "SteamAPI_ISteamUserStats_FindOrCreateLeaderboard")
		bind(&fnFindLeaderboard, "SteamAPI_ISteamUserStats_FindLeaderboard")
		bind(&fnUploadLeaderboardScore, "SteamAPI_ISteamUserStats_UploadLeaderboardScore")
		bind(&fnDownloadLeaderboardEntries, "SteamAPI_ISteamUserStats_DownloadLeaderboardEntries")
		bind(&fnGetDownloadedLeaderboardEntry, "SteamAPI_ISteamUserStats_GetDownloadedLeaderboardEntry")

		// ISteamNetworkingSockets, isteamnetworkingsockets.h.
		bind(&fnCreateListenSocketP2P, "SteamAPI_ISteamNetworkingSockets_CreateListenSocketP2P")
		bind(&fnConnectP2P, "SteamAPI_ISteamNetworkingSockets_ConnectP2P")
		bind(&fnAcceptConnection, "SteamAPI_ISteamNetworkingSockets_AcceptConnection")
		bind(&fnSendMessageToConnection, "SteamAPI_ISteamNetworkingSockets_SendMessageToConnection")
		bind(&fnReceiveMessagesOnConnection, "SteamAPI_ISteamNetworkingSockets_ReceiveMessagesOnConnection")
		bind(&fnCloseConnection, "SteamAPI_ISteamNetworkingSockets_CloseConnection")
		bind(&fnCloseListenSocket, "SteamAPI_ISteamNetworkingSockets_CloseListenSocket")
		bind(&fnGetConnectionInfo, "SteamAPI_ISteamNetworkingSockets_GetConnectionInfo")
	}

	steamInterfaces.matchmaking = fnSteamMatchmaking()
	steamInterfaces.sockets = fnSteamNetworkingSockets()
	steamInterfaces.userStats = fnSteamUserStats()
	if steamInterfaces.matchmaking == 0 || steamInterfaces.sockets == 0 || steamInterfaces.userStats == 0 {
		return fmt.Errorf("steam: flat API accessors returned nil interfaces")
	}
	return nil
}

// unbindSteamAPI forgets the function pointers after a failed bind so a later
// Init retries cleanly. go-steamworks holds its own reference to the DLL, so
// dropping ours does not unload it.
func unbindSteamAPI() {
	if steamLib != 0 {
		syscall.FreeLibrary(syscall.Handle(steamLib))
	}
	steamLib = 0
	steamInterfaces = struct {
		matchmaking uintptr
		sockets     uintptr
		userStats   uintptr
	}{}
}

// ---------------------------------------------------------------------------
// Callback and call-result payloads
// ---------------------------------------------------------------------------

// LobbyEnter_t, isteammatchmaking.h.
type lobbyEnter struct {
	LobbyID         uint64
	ChatPermissions uint32
	Locked          bool
	_               [3]byte
	EnterResponse   uint32
}

// LobbyDataUpdate_t, isteammatchmaking.h.
type lobbyDataUpdate struct {
	LobbyID  uint64
	MemberID uint64
	Success  uint8
	_        [7]byte
}

// LobbyChatUpdate_t, isteammatchmaking.h.
type lobbyChatUpdate struct {
	LobbyID      uint64
	UserChanged  uint64
	MakingChange uint64
	StateChange  uint32
	_            uint32
}

// LobbyChatMsg_t, isteammatchmaking.h.
type lobbyChatMsg struct {
	LobbyID       uint64
	UserID        uint64
	ChatEntryType uint8
	_             [3]byte
	ChatID        uint32
}

// LobbyMatchList_t, isteammatchmaking.h.
type lobbyMatchList struct {
	Count uint32
}

// LobbyCreated_t, isteammatchmaking.h.
type lobbyCreated struct {
	Result int32 // EResult
	_      int32
	Lobby  uint64
}

// SteamAPICallCompleted_t, isteamutils.h.
type steamAPICallCompleted struct {
	AsyncCall uint64 // SteamAPICall_t
	Callback  int32
	CubParam  uint32
}

// LeaderboardFindResult_t, isteamuserstats.h.
type leaderboardFindResult struct {
	Leaderboard uint64 // SteamLeaderboard_t
	Found       uint8
	_           [7]byte
}

// LeaderboardScoresDownloaded_t, isteamuserstats.h.
type leaderboardScoresDownloaded struct {
	Leaderboard uint64 // SteamLeaderboard_t
	Entries     uint64 // SteamLeaderboardEntries_t
	Count       int32
	_           uint32
}

// LeaderboardScoreUploaded_t, isteamuserstats.h.
type leaderboardScoreUploaded struct {
	Success            uint8
	_                  [7]byte
	Leaderboard        uint64 // SteamLeaderboard_t
	Score              int32
	ScoreChanged       uint8
	_                  [3]byte
	GlobalRankNew      int32
	GlobalRankPrevious int32
}

// leaderboardEntry mirrors LeaderboardEntry_t (isteamuserstats.h), the struct
// filled in by GetDownloadedLeaderboardEntry.
type leaderboardEntry struct {
	UserID       uint64 // CSteamID
	GlobalRank   int32
	Score        int32
	DetailsCount int32
	_            int32
	UGC          uint64 // UGCHandle_t
}

// steamNetworkingIdentity mirrors SteamNetworkingIdentity
// (steamnetworkingtypes.h:257): int m_eType, int m_cbSize and a 128-byte union.
// The union holds uint64 values, so it is modelled as [16]uint64 to keep the
// C alignment.
type steamNetworkingIdentity struct {
	Type   int32
	CBSize int32
	Un     [16]uint64
}

const (
	// k_ESteamNetworkingIdentityType_SteamID, steamnetworkingtypes.h.
	steamIdentityTypeSteamID = 16
)

// setSteamID mirrors SteamNetworkingIdentity::SetSteamID64.
func (id *steamNetworkingIdentity) setSteamID(steamID uint64) {
	*id = steamNetworkingIdentity{Type: steamIdentityTypeSteamID, CBSize: 8}
	id.Un[0] = steamID
}

// steamID mirrors SteamNetworkingIdentity::GetSteamID64.
func (id *steamNetworkingIdentity) steamID() uint64 {
	if id.Type != steamIdentityTypeSteamID || id.CBSize != 8 {
		return 0
	}
	return id.Un[0]
}

// steamNetworkingMessage mirrors SteamNetworkingMessage_t
// (steamnetworkingtypes.h:844), in field order. m_pData..m_nUserData are read;
// m_pfnRelease is called through releaseMessage.
type steamNetworkingMessage struct {
	Data             unsafe.Pointer
	Size             int32
	Conn             hSteamNetConnection
	IdentityPeer     steamNetworkingIdentity
	ConnUserData     int64
	UsecTimeReceived int64
	MessageNumber    int64
	PfnFreeData      uintptr
	PfnRelease       uintptr
	Channel          int32
	Flags            int32
	UserData         int64
	IdxLane          uint16
	Pad1             uint16
}

// steamNetConnectionInfo mirrors SteamNetConnectionInfo_t
// (steamnetworkingtypes.h:673).
type steamNetConnectionInfo struct {
	IdentityRemote        steamNetworkingIdentity
	UserData              int64
	ListenSocket          hSteamListenSocket
	AddrRemote            [18]byte // SteamNetworkingIPAddr
	Pad1                  uint16
	POPRemote             uint32
	POPRelay              uint32
	State                 int32 // ESteamNetworkingConnectionState
	EndReason             int32
	EndDebug              [128]byte
	ConnectionDescription [128]byte
	Flags                 int32
	Reserved              [63]uint32
}

// steamNetConnectionStatusChanged mirrors
// SteamNetConnectionStatusChangedCallback_t (isteamnetworkingsockets.h:1021):
// HSteamNetConnection m_hConn; SteamNetConnectionInfo_t m_info;
// ESteamNetworkingConnectionState m_eOldState.
type steamNetConnectionStatusChanged struct {
	Conn     hSteamNetConnection
	_        uint32
	Info     steamNetConnectionInfo
	OldState int32
	_        int32
}

// Compile-time size assertions against the C layouts. Indexing a one-element
// array with a constant only compiles when the index is 0, so a wrong size is
// a compile error (negative or out-of-range index).
var (
	_ = [1]struct{}{}[unsafe.Sizeof(lobbyEnter{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(lobbyDataUpdate{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(lobbyChatUpdate{})-32]
	_ = [1]struct{}{}[unsafe.Sizeof(lobbyChatMsg{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(lobbyMatchList{})-4]
	_ = [1]struct{}{}[unsafe.Sizeof(lobbyCreated{})-16]
	_ = [1]struct{}{}[unsafe.Sizeof(steamAPICallCompleted{})-16]
	_ = [1]struct{}{}[unsafe.Sizeof(leaderboardFindResult{})-16]
	_ = [1]struct{}{}[unsafe.Sizeof(leaderboardScoresDownloaded{})-24]
	_ = [1]struct{}{}[unsafe.Sizeof(leaderboardScoreUploaded{})-32]
	_ = [1]struct{}{}[unsafe.Sizeof(leaderboardEntry{})-32]
	_ = [1]struct{}{}[unsafe.Sizeof(steamNetworkingIdentity{})-136]
	_ = [1]struct{}{}[unsafe.Sizeof(steamNetworkingMessage{})-216]
	_ = [1]struct{}{}[unsafe.Sizeof(steamNetConnectionInfo{})-696]
	_ = [1]struct{}{}[unsafe.Sizeof(steamNetConnectionStatusChanged{})-712]
)
