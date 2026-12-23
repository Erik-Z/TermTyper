package game

import (
	"termtyper/internal/ports"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"charm.land/bubbles/v2/stopwatch"
	"charm.land/bubbles/v2/timer"
	tea "charm.land/bubbletea/v2"
	"github.com/muesli/termenv"
)

type model struct {
	stateMachine    *StateMachine
	styles          Styles
	width, height   int
	stores          ports.Stores
	session         *ports.Session
	termProfile     termenv.Profile
	foregroundColor termenv.Color
	palette         *PaletteHandler
	palettePanel    string
	ui              *bloom.Root
	paletteAnim     anim.Presence
	raceHub         ports.Multiplayer
	raceInbox       chan ports.RaceEvent
	raceDone        <-chan struct{}
	cursor          *tea.Cursor
	backendTick     func() tea.Cmd
}

// BackendTickMsg is a heartbeat from an embedding backend (Steam callbacks).
type BackendTickMsg struct{}

type State interface{}

type Timer struct {
	timer     timer.Model
	duration  time.Duration
	timedout  bool
	isRunning bool
	startTime time.Time
	elapsed   time.Duration
}

type StopWatch struct {
	stopwatch stopwatch.Model
	isRunning bool
	startTime time.Time
}

type StringStyle func(string) termenv.Style

type Styles struct {
	correct    StringStyle
	mistake    StringStyle
	toEnter    StringStyle
	themeFunc  StringStyle
	themeColor string
}

func (t *Timer) Elapsed() time.Duration {
	if t.timedout {
		return t.duration
	}
	if !t.isRunning {
		return 0
	}
	return time.Since(t.startTime)
}

func (sw *StopWatch) Elapsed() time.Duration {
	if !sw.isRunning {
		return 0
	}
	return time.Since(sw.startTime)
}
