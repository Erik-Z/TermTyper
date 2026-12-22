package ports

import "time"

// RaceCountdown is how long players get before a race starts.
const RaceCountdown = 3 * time.Second

// RaceEventKind identifies what a RaceEvent reports.
type RaceEventKind int

const (
	// RaceWaiting says the player is alone in a room with Room.
	RaceWaiting RaceEventKind = iota
	// RaceStarted carries the shared Target and the StartAt time.
	RaceStarted
	// RaceProgress carries both players' typed counts and WPM.
	RaceProgress
	// RaceFinished carries the winner and both WPMs.
	RaceFinished
	// RaceOpponentLeft means the other player disconnected or left.
	RaceOpponentLeft
)

// RaceEvent is what the multiplayer backend tells one player's session about.
type RaceEvent struct {
	Kind             RaceEventKind
	Room             string
	Opponent         string
	Target           []rune
	StartAt          time.Time
	SelfProgress     int
	OpponentProgress int
	SelfWPM          float64
	OpponentWPM      float64
	Winner           string
	SelfWon          bool
}

// Multiplayer creates one player handle per game session. One hub is shared
// by every session of the process.
type Multiplayer interface {
	Join(name string, newTarget func() []rune, notify func(RaceEvent), done <-chan struct{}) RaceSession
}

// RaceSession is one session's handle on the multiplayer backend. Its methods
// are safe for concurrent use.
type RaceSession interface {
	// Matchmake puts the player in the first open room, creating one if
	// needed, and returns the room code.
	Matchmake() string
	// CreateRoom puts the player alone in a fresh room and returns its code.
	CreateRoom() string
	// JoinRoom enters an existing room by code.
	JoinRoom(code string) (string, error)
	// Progress reports the player's typed count and current WPM.
	Progress(typed int, wpm float64)
	// Finish reports that the player completed the target.
	Finish(wpm float64)
	// Rematch votes for another race in the same room; both votes start it.
	Rematch()
	// Leave frees the player's seat.
	Leave()
}
