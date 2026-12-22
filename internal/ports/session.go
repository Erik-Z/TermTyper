package ports

import (
	"sync"
	"time"
)

// Session is the mutable per-connection state shared by the TUI and the
// backend that serves it. The TUI serializes its updates through Lock.
type Session struct {
	mu            sync.Mutex
	User          *ApplicationUser
	RemoteAddr    string
	Authenticated bool
	LastActivity  time.Time
}

// Lock serializes access to the session, as the TUI's update and view loops
// both read and write it.
func (s *Session) Lock() { s.mu.Lock() }

// Unlock releases the lock taken by Lock.
func (s *Session) Unlock() { s.mu.Unlock() }
