// Package sshbackend serves the TermTyper TUI over SSH. It is the SSH
// adapter for the game's ports: the SQLite store lives in database and the
// in-process race hub in race.
package sshbackend

import (
	"runtime"
	"time"

	"termtyper/internal/game"
	"termtyper/internal/ports"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"charm.land/wish/v2/bubbletea"
	"github.com/charmbracelet/colorprofile"
	"github.com/muesli/termenv"
)

// ProgramHandler builds the tea program for one SSH session. It is wish's
// default handler, except that on Windows the output is wrapped to compensate
// for the pty's newline translation (see columnPreservingWriter).
func ProgramHandler(stores ports.Stores, multiplayer ports.Multiplayer) bubbletea.ProgramHandler {
	return func(s ssh.Session) *tea.Program {
		defer RecoverSession()
		finish := TraceSession(s.RemoteAddr().String())
		defer finish()

		m, opts := TeaHandler(stores, multiplayer, s)
		opts = append(opts, bubbletea.MakeOptions(s)...)
		if runtime.GOOS == "windows" {
			opts = append(opts, tea.WithOutput(newColumnPreservingWriter(s)))
		}
		return tea.NewProgram(m, opts...)
	}
}

// TeaHandler builds the TUI model for one SSH session and the program options
// its terminal needs.
func TeaHandler(stores ports.Stores, multiplayer ports.Multiplayer, s ssh.Session) (tea.Model, []tea.ProgramOption) {
	pty, _, ok := s.Pty()
	width, height := WindowSize(pty.Window)

	envs := s.Environ()
	if ok {
		envs = append(envs, "TERM="+pty.Term)
	}

	// The SSH session is not a TTY file, so bubbletea would detect no color
	// support. The client's environment is the truth here. wish does this for
	// Unix sessions but not on Windows, so do it ourselves on every platform.
	profile := colorprofile.Env(envs)

	sess := &ports.Session{
		RemoteAddr:   s.RemoteAddr().String(),
		LastActivity: time.Now(),
		User:         game.NewGuestUser(),
	}

	m := game.NewModel(
		game.TermenvProfile(profile),
		termenv.ANSIWhite,
		width,
		height,
		sess,
		stores,
		multiplayer,
		s.Context().Done(),
	)

	return m, []tea.ProgramOption{tea.WithColorProfile(profile)}
}

// WindowSize is the session's terminal size, with a sane fallback for clients
// that report nothing.
func WindowSize(win ssh.Window) (int, int) {
	width, height := 80, 24
	if win.Width > 0 {
		width = win.Width
	}
	if win.Height > 0 {
		height = win.Height
	}
	return width, height
}
