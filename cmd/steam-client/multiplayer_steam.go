//go:build steam

package main

import (
	"termtyper/internal/backend/steam"
	"termtyper/internal/ports"
)

// newMultiplayer uses Steam lobbies when the Steamworks build is on.
func newMultiplayer() ports.Multiplayer { return steam.NewSteamMultiplayer() }
