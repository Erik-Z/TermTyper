# internal/backend/steam

Steamworks adapter for the TermTyper desktop client. It is a separate player
pool from the SSH backend and imports nothing from `internal/backend/ssh`.

## Always builds (no SDK)

| File | What it provides |
| --- | --- |
| `identity.go` | `Identity`, `Init`, `Shutdown`, `Available`, `RunCallbacks`, `Tick`, the `backendHooks` the tagged build swaps |
| `multiplayer.go` | `LocalSession`, an offline `ports.Multiplayer` |
| `wire.go` | race packet encoding and lobby-ID room codes (pure Go, unit tested) |

Without the `steam` build tag, `Init` returns `Identity{Name: "Player"}` and
`ErrSteamUnavailable` (callers may ignore it), `Available` is false, and
`LocalSession` accepts a room code and reports `RaceWaiting` once - a player
waits alone and nothing else happens. The desktop client therefore compiles
and runs outside Steam.

## Steam-backed build

`steam_works.go`, `steam_api.go`, `steam_multiplayer.go` and
`steam_leaderboard.go` are compiled with `steam && windows`. There is **no
cgo**: the build is pure Go and needs no C compiler.

```powershell
go build -tags steam ./cmd/steam-client
go build -tags steam ./internal/backend/steam
go test -tags steam ./internal/backend/steam
```

Requirements for a local run:

1. Windows.
2. `steam_api64.dll` next to the executable - for local runs from the repo
   root the DLL is already there (also vendored copies under
   `third_party/steamworks/lib/`).
3. `steam_appid.txt` containing `480` (Spacewar, the public test app) in the
   working directory, or a real AppID for production.
4. The Steam client running and logged in for anything that talks to Steam.
   The package still builds and its unit tests run without it.

The interface versions bound are those of the SDK vendored in
`third_party/steamworks/` (`SteamMatchmaking_v009`,
`SteamNetworkingSockets_SteamAPI_v013`, `SteamUserStats_v013`,
`SteamUtils_v011`); a much older `steam_api64.dll` fails to bind and the
adapter falls back to offline mode with an error.

## What the Steam build wires up

- **Identity**: `SteamAPI_InitFlat` / `SteamAPI_Shutdown` through
  go-steamworks, `ISteamUser::GetSteamID` and
  `ISteamFriends::GetPersonaName`.
- **Callbacks**: manual dispatch (`ManualDispatch_*`) pumped from
  `Tick`/`RunCallbacks`.
- **Steam Cloud**: `Cloud` pulls/pushes the local SQLite file through
  `ISteamRemoteStorage`. Pull before opening the database, push after closing
  or checkpointing it.
- **Achievements**: `UnlockAchievement`, `AchievementUnlocked`,
  `ClearAchievement` through go-steamworks.
- **Leaderboards**: `FindOrCreateLeaderboard`, `FindLeaderboard`,
  `UploadLeaderboardScore`, `DownloadLeaderboardEntries`.
- **Multiplayer**: `SteamMultiplayer` (`ports.Multiplayer`) creates/joins
  lobbies, exchanges metadata, and races over P2P connections. Room codes are
  the lobby SteamID in Crockford base32. Race packets are delivered to the
  game through the `notify` callback (`program.Send` on the Bubble Tea side).

### go-steamworks vs purego

| API | Bound through |
| --- | --- |
| Init/Shutdown, manual dispatch, persona name, SteamID | go-steamworks (Shutdown is bound flat) |
| Steam Cloud (`FileWrite`/`FileRead`/`GetFileSize`) | go-steamworks |
| Achievements (`SetAchievement`, `GetAchievement`, `ClearAchievement`, `StoreStats`) | go-steamworks |
| `ISteamMatchmaking` (lobbies, chat, member data) | purego |
| `ISteamNetworkingSockets` (listen socket, P2P, messages, connection info) | purego |
| `ISteamUserStats` (leaderboards) | purego |
| `SteamAPI_ManualDispatch_GetAPICallResult` | purego |

purego v0.11.3 does not provide `Dlopen` on Windows, so `steam_api.go` opens
`steam_api64.dll` with `syscall.LoadLibrary` (the same thing go-steamworks
does) and binds symbols with `purego.RegisterLibFunc`.

### Async work is polled, not callback-driven

- Lobby create/join/list and leaderboard operations register their
  `SteamAPICall_t`; the tick pump polls
  `SteamAPI_ManualDispatch_GetAPICallResult` for them.
- Lobby state is polled every tick with `GetNumLobbyMembers`,
  `GetLobbyMemberByIndex`, `GetLobbyMemberData` and `GetLobbyData`; member
  changes drive the race events.
- Lobby chat is only a queue of IDs from `LobbyChatMsg_t`; the payload is
  retrieved with `GetLobbyChatEntry` during the tick.
- P2P packets are drained with `ReceiveMessagesOnConnection`, and connection
  state is polled with `GetConnectionInfo` (this SDK has no exported
  `GetConnectionState`).
- The callback queue is used directly only for what cannot be polled: lobby
  membership hints, chat IDs and incoming connection handles
  (`SteamNetConnectionStatusChangedCallback_t`), which are needed to call
  `AcceptConnection`. No C function-pointer callbacks are registered.

### Struct layouts

Every mirrored struct in `steam_api.go` is transcribed from the headers in
`third_party/steamworks/steam/`, documented with its header reference, and
size-asserted at compile time with `unsafe.Sizeof` (`LobbyEnter_t` 24,
`LobbyDataUpdate_t` 24, `LobbyChatUpdate_t` 32, `LobbyChatMsg_t` 24,
`LobbyMatchList_t` 4, `LobbyCreated_t` 16, `SteamAPICallCompleted_t` 16,
`LeaderboardFindResult_t` 16, `LeaderboardScoresDownloaded_t` 24,
`LeaderboardScoreUploaded_t` 32, `LeaderboardEntry_t` 32,
`SteamNetworkingIdentity` 136, `SteamNetworkingMessage_t` 216,
`SteamNetConnectionInfo_t` 696,
`SteamNetConnectionStatusChangedCallback_t` 712). On Windows the SDK uses
`VALVE_CALLBACK_PACK_LARGE` (pack 8), which matches Go's natural layout; field
offsets are additionally pinned by tests.

## Known limitations

- One active race session per process; Steam callbacks are routed to it.
- The host (lobby owner) generates the shared race words and start time.
- `Matchmake` and `CreateRoom` return an empty code; the real code arrives in
  the `RaceWaiting` event because Steam answers asynchronously. `JoinRoom`
  returns the code immediately because it is derived from the lobby ID.
- This SDK has no `ReleaseLeaderboardEntries`; `isteamuserstats.h` documents
  that downloaded entries are freed when the result is consumed, which the
  poll does.
- A real lobby/P2P race has not been exercised here: that needs the Steam
  client running with two accounts. The DLL is loaded and the flat symbols are
  verified against it, but the runtime behavior is untested.
