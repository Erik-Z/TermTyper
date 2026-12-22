//go:build !steam

package main

import (
	"termtyper/internal/backend/steam"
	"termtyper/internal/ports"
)

// newMultiplayer uses the local session unless the Steamworks build is on.
func newMultiplayer() ports.Multiplayer { return steam.NewLocalSession() }
