package steam

import (
	"errors"
	"math/rand/v2"
	"strings"
	"sync"

	"termtyper/internal/ports"
)

// ErrRoomCodeRequired is returned by JoinRoom when no code was entered.
var ErrRoomCodeRequired = errors.New("steam: room code is required")

// LocalSession is the offline multiplayer adapter. It implements
// ports.Multiplayer so the desktop client always has a race backend: a player
// who joins a room gets RaceWaiting and then nothing, because there are no
// opponents to pair with. It never panics and never blocks.
type LocalSession struct{}

var _ ports.Multiplayer = (*LocalSession)(nil)

// NewLocalSession returns an offline multiplayer hub.
func NewLocalSession() *LocalSession { return &LocalSession{} }

// Join registers one player. newTarget and done are unused offline; notify
// receives the RaceWaiting event for the room.
func (l *LocalSession) Join(name string, newTarget func() []rune, notify func(ports.RaceEvent), done <-chan struct{}) ports.RaceSession {
	return &localRaceSession{name: name, notify: notify, done: done}
}

// localRaceSession is one offline player. All opponents are absent, so it
// only ever reports RaceWaiting.
type localRaceSession struct {
	mu     sync.Mutex
	name   string
	notify func(ports.RaceEvent)
	done   <-chan struct{}
	room   string
}

var _ ports.RaceSession = (*localRaceSession)(nil)

// Matchmake puts the player in a fresh local room.
func (s *localRaceSession) Matchmake() string { return s.enter(newRoomCode()) }

// CreateRoom puts the player alone in a fresh local room.
func (s *localRaceSession) CreateRoom() string { return s.enter(newRoomCode()) }

// JoinRoom enters the code the player typed. Offline there is no way to tell
// whether the room exists, so any non-empty code is accepted and the player
// simply waits in it.
func (s *localRaceSession) JoinRoom(code string) (string, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return "", ErrRoomCodeRequired
	}
	return s.enter(code), nil
}

// Progress is a no-op offline.
func (s *localRaceSession) Progress(typed int, wpm float64) {}

// Finish is a no-op offline.
func (s *localRaceSession) Finish(wpm float64) {}

// Rematch is a no-op offline.
func (s *localRaceSession) Rematch() {}

// Leave frees the room.
func (s *localRaceSession) Leave() {
	s.mu.Lock()
	s.room = ""
	s.mu.Unlock()
}

// enter records the room and tells the caller it is waiting in it.
func (s *localRaceSession) enter(code string) string {
	s.mu.Lock()
	s.room = code
	notify := s.notify
	s.mu.Unlock()

	if notify != nil {
		notify(ports.RaceEvent{Kind: ports.RaceWaiting, Room: code})
	}
	return code
}

// newRoomCode makes a four letter code in the same alphabet the SSH race hub
// uses (no vowels, so codes cannot spell words).
func newRoomCode() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	var b strings.Builder
	for i := 0; i < 4; i++ {
		b.WriteByte(alphabet[rand.IntN(len(alphabet))])
	}
	return b.String()
}
