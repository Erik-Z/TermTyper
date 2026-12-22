//go:build steam && windows

package steam

// Steam leaderboards over ISteamUserStats, called through purego.
//
// The async calls are registered in pendingCalls and completed by the tick
// pump (SteamAPI_ManualDispatch_GetAPICallResult). This SDK has no
// ReleaseLeaderboardEntries: isteamuserstats.h documents that the entries
// handle is freed once the LeaderboardScoresDownloaded_t result is consumed,
// which happens inside the poll below.

import (
	"errors"
)

// LeaderboardSortMethod is ELeaderboardSortMethod.
type LeaderboardSortMethod int32

const (
	LeaderboardSortAscending  LeaderboardSortMethod = 1
	LeaderboardSortDescending LeaderboardSortMethod = 2
)

// LeaderboardDisplayType is ELeaderboardDisplayType.
type LeaderboardDisplayType int32

const (
	LeaderboardDisplayNumeric          LeaderboardDisplayType = 1
	LeaderboardDisplayTimeSeconds      LeaderboardDisplayType = 2
	LeaderboardDisplayTimeMilliseconds LeaderboardDisplayType = 3
)

// LeaderboardDataRequest is ELeaderboardDataRequest.
type LeaderboardDataRequest int32

const (
	LeaderboardDataGlobal           LeaderboardDataRequest = 0
	LeaderboardDataGlobalAroundUser LeaderboardDataRequest = 1
	LeaderboardDataFriends          LeaderboardDataRequest = 2
	LeaderboardDataUsers            LeaderboardDataRequest = 3
)

// ErrLeaderboardNotFound is returned when an operation needs a leaderboard
// handle that was not found yet.
var ErrLeaderboardNotFound = errors.New("steam: leaderboard not found")

// Leaderboard is a handle to a Steam leaderboard.
type Leaderboard struct {
	Name   string
	handle uint64
}

// LeaderboardEntry is one downloaded row.
type LeaderboardEntry struct {
	SteamID    uint64
	GlobalRank int32
	Score      int32
	Details    []int32
}

// LeaderboardUpload is the result of uploading a score.
type LeaderboardUpload struct {
	Score              int32
	ScoreChanged       bool
	GlobalRankNew      int32
	GlobalRankPrevious int32
}

// FindOrCreateLeaderboard asks Steam for a leaderboard, creating it on first
// use. The result is delivered on the returned channel once callbacks are
// pumped; a zero-handle Leaderboard means the lookup failed.
func FindOrCreateLeaderboard(name string, sort LeaderboardSortMethod, display LeaderboardDisplayType) (<-chan Leaderboard, error) {
	if !Available() {
		return nil, ErrSteamUnavailable
	}
	result := make(chan Leaderboard, 1)

	steamMu.Lock()
	defer steamMu.Unlock()

	call := fnFindOrCreateLeaderboard(steamInterfaces.userStats, name, int32(sort), int32(display))
	registerLeaderboardFind(call, name, result)
	return result, nil
}

// FindLeaderboard looks up an existing leaderboard without creating it.
func FindLeaderboard(name string) (<-chan Leaderboard, error) {
	if !Available() {
		return nil, ErrSteamUnavailable
	}
	result := make(chan Leaderboard, 1)

	steamMu.Lock()
	defer steamMu.Unlock()

	call := fnFindLeaderboard(steamInterfaces.userStats, name)
	registerLeaderboardFind(call, name, result)
	return result, nil
}

func registerLeaderboardFind(call uint64, name string, result chan<- Leaderboard) {
	registerCallResult(call, cbLeaderboardFindResult, func(r leaderboardFindResult, failed bool) []func() {
		lb := Leaderboard{Name: name}
		if !failed && r.Found != 0 {
			lb.handle = r.Leaderboard
		}
		return []func(){func() { result <- lb }}
	})
}

// UploadLeaderboardScore submits a score. keepBest keeps the better of the
// stored and the new score instead of forcing the new one.
func UploadLeaderboardScore(lb Leaderboard, score int32, details []int32, keepBest bool) (<-chan LeaderboardUpload, error) {
	if !Available() {
		return nil, ErrSteamUnavailable
	}
	if lb.handle == 0 {
		return nil, ErrLeaderboardNotFound
	}
	result := make(chan LeaderboardUpload, 1)
	method := int32(2) // k_ELeaderboardUploadScoreMethodForceUpdate
	if keepBest {
		method = 1 // k_ELeaderboardUploadScoreMethodKeepBest
	}
	var detailsPtr *int32
	if len(details) > 0 {
		detailsPtr = &details[0]
	}

	steamMu.Lock()
	defer steamMu.Unlock()
	call := fnUploadLeaderboardScore(steamInterfaces.userStats, lb.handle, method, score, detailsPtr, int32(len(details)))
	registerCallResult(call, cbLeaderboardScoreUploaded, func(r leaderboardScoreUploaded, failed bool) []func() {
		up := LeaderboardUpload{Score: r.Score}
		if !failed && r.Success != 0 {
			up.ScoreChanged = r.ScoreChanged != 0
			up.GlobalRankNew = r.GlobalRankNew
			up.GlobalRankPrevious = r.GlobalRankPrevious
		}
		return []func(){func() { result <- up }}
	})
	return result, nil
}

// DownloadLeaderboardEntries fetches a range of rows (1-based, inclusive).
func DownloadLeaderboardEntries(lb Leaderboard, request LeaderboardDataRequest, start, end int) (<-chan []LeaderboardEntry, error) {
	if !Available() {
		return nil, ErrSteamUnavailable
	}
	if lb.handle == 0 {
		return nil, ErrLeaderboardNotFound
	}
	result := make(chan []LeaderboardEntry, 1)

	steamMu.Lock()
	defer steamMu.Unlock()
	call := fnDownloadLeaderboardEntries(steamInterfaces.userStats, lb.handle, int32(request), int32(start), int32(end))
	registerCallResult(call, cbLeaderboardScoresDownloaded, func(r leaderboardScoresDownloaded, failed bool) []func() {
		var entries []LeaderboardEntry
		if !failed {
			for i := int32(0); i < r.Count; i++ {
				var row leaderboardEntry
				var details [64]int32
				ok := fnGetDownloadedLeaderboardEntry(
					steamInterfaces.userStats,
					r.Entries,
					i,
					&row,
					&details[0],
					int32(len(details)),
				)
				if !ok {
					continue
				}
				entry := LeaderboardEntry{SteamID: row.UserID, GlobalRank: row.GlobalRank, Score: row.Score}
				for j := int32(0); j < row.DetailsCount && int(j) < len(details); j++ {
					entry.Details = append(entry.Details, details[j])
				}
				entries = append(entries, entry)
			}
		}
		return []func(){func() { result <- entries }}
	})
	return result, nil
}
