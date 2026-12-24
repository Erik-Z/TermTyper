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

	if identity.SteamID != 0 {
		if user, err := stores.Users.FindOrCreateSteamUser(identity.SteamID, identity.Name); err == nil {
			session.User = user
		}
	}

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
		game.WithScreenColors(ebitenwindow.DefaultForeground, ebitenwindow.DefaultBackground),
	)
}

func openStores() (ports.Stores, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ports.Stores{}, err
	}
	return database.Open(filepath.Join(configDir, "TermTyper", "users.db"))
}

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
