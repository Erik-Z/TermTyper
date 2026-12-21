// Package race pairs players into 1v1 typing races, either by matchmaking or
// by room code.
package race

import (
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
)

// Countdown is how long players get before a race starts.
const Countdown = 3 * time.Second

// Errors reported by JoinRoom.
var (
	ErrNoSuchRoom = errors.New("no such room")
	ErrRoomFull   = errors.New("room is full")
)

// Kind identifies what an Event reports.
type Kind int

const (
	// EventWaiting says the player is alone in a room with Code.
	EventWaiting Kind = iota
	// EventStarted carries the shared Target and the StartAt time.
	EventStarted
	// EventProgress carries both players' typed counts and WPM.
	EventProgress
	// EventFinished carries the winner and both WPMs.
	EventFinished
	// EventOpponentLeft means the other player disconnected or left.
	EventOpponentLeft
)

// Event is what the hub tells one player's session about.
type Event struct {
	Kind             Kind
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

// Player is one session's handle on the hub. Its methods are safe for
// concurrent use.
type Player struct {
	hub       *Hub
	name      string
	newTarget func() []rune
	notify    func(Event)
	done      <-chan struct{}
	room      *Room
	seat      int
}

// Hub owns the rooms. One hub is shared by every session of the process.
type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{rooms: map[string]*Room{}}
}

// Room is one lobby: two seats, a race once both are taken.
type Room struct {
	code     string
	players  [2]*Player
	target   []rune
	startAt  time.Time
	progress [2]int
	wpm      [2]float64
	finished [2]bool
	winner   int
	racing   bool
	ready    bool
	rematch  [2]bool
}

// Join registers a player. newTarget supplies the words for a race started in
// this player's room, notify receives events, and done closes when the session
// ends.
func (h *Hub) Join(name string, newTarget func() []rune, notify func(Event), done <-chan struct{}) *Player {
	return &Player{hub: h, name: name, newTarget: newTarget, notify: notify, done: done}
}

// Matchmake puts the player in the first open room, creating one if needed.
// The returned code identifies the room.
func (p *Player) Matchmake() string {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()

	for _, room := range p.hub.rooms {
		room.prune()
		if room.open() {
			return room.join(p)
		}
	}
	return p.hub.newRoom().join(p)
}

// CreateRoom puts the player alone in a fresh room.
func (p *Player) CreateRoom() string {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()
	return p.hub.newRoom().join(p)
}

// JoinRoom enters an existing room by code.
func (p *Player) JoinRoom(code string) (string, error) {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()

	room, ok := p.hub.rooms[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return "", ErrNoSuchRoom
	}
	room.prune()
	if !room.open() {
		return "", ErrRoomFull
	}
	return room.join(p), nil
}

// liveRoom drops disconnected occupants first.
func (p *Player) liveRoom() *Room {
	room := p.room
	if room == nil {
		return nil
	}
	room.prune()
	return p.room
}

// Progress reports the player's typed count and current WPM.
func (p *Player) Progress(typed int, wpm float64) {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()

	room := p.liveRoom()
	if room == nil || !room.racing || room.finished[p.seat] {
		return
	}
	room.progress[p.seat] = typed
	room.wpm[p.seat] = wpm
	room.broadcastProgress()
}

// Finish reports that the player completed the target.
func (p *Player) Finish(wpm float64) {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()

	room := p.liveRoom()
	if room == nil || !room.racing || room.finished[p.seat] {
		return
	}
	room.finished[p.seat] = true
	room.wpm[p.seat] = wpm
	room.racing = false
	if room.winner < 0 {
		room.winner = p.seat
	}
	room.rematch = [2]bool{}
	room.broadcastFinished()
}

// Rematch votes for another race in the same room; both votes start it.
func (p *Player) Rematch() {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()

	room := p.liveRoom()
	if room == nil || room.racing {
		return
	}
	room.rematch[p.seat] = true
	room.ready = true
	if room.players[0] != nil && room.players[1] != nil && room.rematch[0] && room.rematch[1] {
		room.start()
		return
	}
	p.hub.pairWaiting()
}

// Leave frees the player's seat. The other player stays in the room waiting.
func (p *Player) Leave() {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()

	room := p.room
	if room == nil {
		return
	}
	p.room = nil
	room.remove(p.seat)
}

// Name is the player's display name.
func (p *Player) Name() string { return p.name }

func (h *Hub) newRoom() *Room {
	code := ""
	for code == "" || h.rooms[code] != nil {
		var b strings.Builder
		for i := 0; i < 4; i++ {
			b.WriteByte("ABCDEFGHJKLMNPQRSTUVWXYZ"[rand.IntN(24)])
		}
		code = b.String()
	}

	room := &Room{code: code, winner: -1, ready: true}
	h.rooms[code] = room
	return room
}

// open reports whether someone may take a seat. A room whose occupant is on
// the results screen stays closed until they ask for a rematch.
func (r *Room) open() bool {
	if r.racing {
		return false
	}
	if r.players[0] == nil && r.players[1] == nil {
		return true
	}
	return r.ready
}

// join seats the player and starts the race when the room is full.
func (r *Room) join(p *Player) string {
	seat := 0
	if r.players[0] != nil {
		seat = 1
	}
	r.players[seat] = p
	p.room = r
	p.seat = seat

	if r.players[0] != nil && r.players[1] != nil {
		r.start()
	} else {
		p.notify(Event{Kind: EventWaiting, Room: r.code, Opponent: ""})
	}
	return r.code
}

// remove clears a seat, ends any race and resets the room for the next pair.
func (r *Room) remove(seat int) {
	leaving := r.players[seat]
	hadResults := r.winner >= 0
	r.players[seat] = nil
	otherSeat := 1 - seat
	other := r.players[otherSeat]

	if other != nil {
		if r.racing || r.winner >= 0 {
			opponent := ""
			if leaving != nil {
				opponent = leaving.name
			}
			other.notify(Event{Kind: EventOpponentLeft, Room: r.code, Opponent: opponent})
		}
		// The remaining player takes seat 0 and waits for someone new.
		r.players[0] = other
		r.players[1] = nil
		other.seat = 0
		other.notify(Event{Kind: EventWaiting, Room: r.code})
	}

	if other != nil && hadResults {
		// The survivor is still on the results screen: no pairing until they
		// ask for a rematch or leave. An aborted race frees them right away.
		r.ready = false
	}

	r.racing = false
	r.winner = -1
	r.rematch = [2]bool{}
	r.progress = [2]int{}
	r.wpm = [2]float64{}
	r.finished = [2]bool{}

	if r.players[0] == nil && r.players[1] == nil && leaving != nil {
		delete(leaving.hub.rooms, r.code)
	}
}

// prune drops a disconnected occupant.
func (r *Room) prune() {
	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil && p.gone() {
			r.remove(seat)
		}
	}
}

// pairWaiting matches two ready single-player rooms, so a player who becomes
// ready after someone else already started waiting still gets paired.
func (h *Hub) pairWaiting() {
	var first *Room
	for _, room := range h.rooms {
		if room.racing || !room.open() {
			continue
		}
		if room.players[0] == nil || room.players[1] != nil {
			continue
		}
		if first == nil {
			first = room
			continue
		}

		p := room.players[0]
		room.players[0] = nil
		delete(h.rooms, room.code)
		first.join(p)
		return
	}
}

func (p *Player) gone() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (r *Room) start() {
	r.target = r.players[0].newTarget()
	r.startAt = time.Now().Add(Countdown)
	r.progress = [2]int{}
	r.wpm = [2]float64{}
	r.finished = [2]bool{}
	r.rematch = [2]bool{}
	r.winner = -1
	r.racing = true
	r.ready = false

	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil {
			p.notify(r.event(seat, EventStarted))
		}
	}
}

func (r *Room) broadcastProgress() {
	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil {
			p.notify(r.event(seat, EventProgress))
		}
	}
}

func (r *Room) broadcastFinished() {
	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil {
			p.notify(r.event(seat, EventFinished))
		}
	}
}

// event builds the view of the race one seat gets.
func (r *Room) event(seat int, kind Kind) Event {
	other := 1 - seat
	e := Event{
		Kind:             kind,
		Room:             r.code,
		Target:           r.target,
		StartAt:          r.startAt,
		SelfProgress:     r.progress[seat],
		OpponentProgress: r.progress[other],
		SelfWPM:          r.wpm[seat],
		OpponentWPM:      r.wpm[other],
	}
	if p := r.players[other]; p != nil {
		e.Opponent = p.name
	}
	if kind == EventFinished {
		e.SelfWon = r.winner == seat
		if winner := r.players[r.winner]; winner != nil {
			e.Winner = winner.name
		}
	}
	return e
}
