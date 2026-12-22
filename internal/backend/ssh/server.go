package sshbackend

import (
	"termtyper/internal/ports"

	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	"charm.land/wish/v2/bubbletea"
	lm "charm.land/wish/v2/logging"
	"charm.land/wish/v2/ratelimiter"
	"golang.org/x/time/rate"
)

// NewServer builds the Wish SSH server that serves the TUI. addr is the
// already-resolved host:port and keyPath the host key.
func NewServer(addr, keyPath string, stores ports.Stores, multiplayer ports.Multiplayer) (*ssh.Server, error) {
	return wish.NewServer(
		wish.WithAddress(addr),
		wish.WithHostKeyPath(keyPath),
		wish.WithMiddleware(
			bubbletea.MiddlewareWithProgramHandler(ProgramHandler(stores, multiplayer)),
			activeterm.Middleware(),
			ratelimiter.Middleware(ratelimiter.NewRateLimiter(rate.Limit(1), 3, 1024)),
			lm.Middleware(),
		),
	)
}
