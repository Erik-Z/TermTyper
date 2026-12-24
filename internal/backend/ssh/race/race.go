package race

import (
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"termtyper/internal/ports"
)

const Countdown = ports.RaceCountdown

var (
	ErrNoSuchRoom = errors.New("no such room")
	ErrRoomFull   = errors.New("room is full")
)

type Player struct {
	hub       *Hub
	name      string
	newTarget func() []rune
	notify    func(ports.RaceEvent)
	done      <-chan struct{}
	room      *Room
	seat      int
}

type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
}

var _ ports.Multiplayer = (*Hub)(nil)

var _ ports.RaceSession = (*Player)(nil)

func NewHub() *Hub {
	return &Hub{rooms: map[string]*Room{}}
}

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

func (h *Hub) Join(name string, newTarget func() []rune, notify func(ports.RaceEvent), done <-chan struct{}) ports.RaceSession {
	return &Player{hub: h, name: name, newTarget: newTarget, notify: notify, done: done}
}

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

func (p *Player) CreateRoom() string {
	p.hub.mu.Lock()
	defer p.hub.mu.Unlock()
	return p.hub.newRoom().join(p)
}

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

func (p *Player) liveRoom() *Room {
	room := p.room
	if room == nil {
		return nil
	}
	room.prune()
	return p.room
}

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

func (r *Room) open() bool {
	if r.racing {
		return false
	}
	if r.players[0] == nil && r.players[1] == nil {
		return true
	}
	return r.ready
}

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
		p.notify(ports.RaceEvent{Kind: ports.RaceWaiting, Room: r.code, Opponent: ""})
	}
	return r.code
}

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
			other.notify(ports.RaceEvent{Kind: ports.RaceOpponentLeft, Room: r.code, Opponent: opponent})
		}

		r.players[0] = other
		r.players[1] = nil
		other.seat = 0
		other.notify(ports.RaceEvent{Kind: ports.RaceWaiting, Room: r.code})
	}

	if other != nil && hadResults {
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

func (r *Room) prune() {
	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil && p.gone() {
			r.remove(seat)
		}
	}
}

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
			p.notify(r.event(seat, ports.RaceStarted))
		}
	}
}

func (r *Room) broadcastProgress() {
	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil {
			p.notify(r.event(seat, ports.RaceProgress))
		}
	}
}

func (r *Room) broadcastFinished() {
	for seat := 0; seat < 2; seat++ {
		if p := r.players[seat]; p != nil {
			p.notify(r.event(seat, ports.RaceFinished))
		}
	}
}

func (r *Room) event(seat int, kind ports.RaceEventKind) ports.RaceEvent {
	other := 1 - seat
	e := ports.RaceEvent{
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
	if kind == ports.RaceFinished {
		e.SelfWon = r.winner == seat
		if winner := r.players[r.winner]; winner != nil {
			e.Winner = winner.name
		}
	}
	return e
}
