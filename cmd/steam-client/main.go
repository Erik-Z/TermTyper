// Command steam-client is TermTyper's standalone desktop client: the shared
// Bubble Tea TUI hosted in an Ebitengine window instead of a terminal.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"termtyper/internal/backend/ssh/database"
	"termtyper/internal/backend/steam"
	"termtyper/internal/game"
	"termtyper/internal/ports"
	"termtyper/internal/ui/ebitenwindow"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/termenv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "steam-client:", err)
		os.Exit(1)
	}
}

func run() error {
	// Offline is fine: without the Steam client the identity falls back to
	// "Player" and the game keeps working locally.
	identity, err := steam.Init()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	defer steam.Shutdown()

	done := make(chan struct{})
	defer close(done)

	return ebitenwindow.Run(ebitenwindow.Options{
		Title: "TermTyper",
		Model: newModel(identity, done),
		Cols:  80,
		Rows:  24,
	})
}

// newModel builds the game for a standalone session. A store that can't open
// becomes an error screen instead of a crash.
func newModel(identity steam.Identity, done <-chan struct{}) tea.Model {
	stores, err := openStores()
	if err != nil {
		return newErrorModel(fmt.Errorf("local database unavailable: %w", err))
	}

	config := ports.DefaultConfig
	session := &ports.Session{
		LastActivity: time.Now(),
		User: &ports.ApplicationUser{
			Id:          -1,
			Username:    identity.Name,
			DisplayName: identity.Name,
			Config:      &config,
		},
	}

	// Steam identity maps onto a local account row so profiles, history and
	// leaderboards treat the player as signed in.
	if identity.SteamID != 0 {
		if user, err := stores.Users.FindOrCreateSteamUser(identity.SteamID, identity.Name); err == nil {
			session.User = user
		}
	}

	// Pump Steam callbacks from inside Bubble Tea, without the game package
	// knowing anything about Steamworks.
	backendTick := func() tea.Cmd {
		return tea.Tick(steam.CallbackInterval, func(time.Time) tea.Msg {
			steam.RunCallbacks()
			return game.BackendTickMsg{}
		})
	}

	return game.NewStandaloneModel(
		termenv.TrueColor,
		termenv.ANSIWhite,
		80, 24,
		session,
		stores,
		newMultiplayer(),
		done,
		backendTick,
		// The window, not a terminal, paints the screen: tell bloom its colors
		// so blending effects such as a dimmed backdrop match it.
		game.WithScreenColors(ebitenwindow.DefaultForeground, ebitenwindow.DefaultBackground),
	)
}

// openStores opens the per-user SQLite database, creating and migrating it on
// first run.
func openStores() (ports.Stores, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ports.Stores{}, err
	}
	return database.Open(filepath.Join(configDir, "TermTyper", "users.db"))
}

// errorModel shows a startup failure in the window instead of exiting.
type errorModel struct{ err error }

func newErrorModel(err error) tea.Model { return errorModel{err: err} }

func (m errorModel) Init() tea.Cmd { return nil }

func (m errorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m errorModel) View() tea.View {
	v := tea.NewView(fmt.Sprintf("TermTyper could not start\n\n  %v\n\nPress q to quit.", m.err))
	v.AltScreen = true
	return v
}
