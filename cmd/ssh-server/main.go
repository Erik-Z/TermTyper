// Command ssh-server is TermTyper's entrypoint: it plays the TUI locally by
// default and serves it over SSH with the serve subcommand.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	sshbackend "termtyper/internal/backend/ssh"
	"termtyper/internal/backend/ssh/database"
	"termtyper/internal/backend/ssh/race"
	"termtyper/internal/game"
	"termtyper/internal/ports"

	tea "charm.land/bubbletea/v2"
	"github.com/muesli/termenv"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var (
	host           = "localhost"
	port           = 22222
	privateKeyPath string
)

var (
	Version       = "dev"
	sshServerFlag bool
	RootCmd       = &cobra.Command{
		Use:  "TermTyper",
		Long: "TermTyper - Terminal Typing Test",
		RunE: func(cmd *cobra.Command, args []string) error {
			termWidth, termHeight, err := term.GetSize(int(os.Stdout.Fd()))

			if err != nil {
				fmt.Println("Error getting terminal size", err)
				return err
			}

			stores, err := database.InitDB()
			if err != nil {
				return err
			}

			raceHub := race.NewHub()

			p := tea.NewProgram(
				game.NewModel(
					game.ResolveColorProfile(termenv.ColorProfile(), os.Environ()),
					termenv.ForegroundColor(),
					termWidth, termHeight,
					&ports.Session{
						LastActivity: time.Now(),
						User:         game.NewGuestUser(),
					},
					stores,
					raceHub,
					nil,
				),
			)

			_, err = p.Run()
			return err
		},
	}
	serveCmd = &cobra.Command{
		Use:  "serve",
		Long: "Serve as an SSH server",
		RunE: func(cmd *cobra.Command, args []string) error {
			resolvedHost, err := resolveHost(host)
			if err != nil {
				return fmt.Errorf("failed to resolve host: %w", err)
			}

			stores, err := database.InitDB()
			if err != nil {
				return err
			}

			s, err := sshbackend.NewServer(
				fmt.Sprintf("%s:%d", resolvedHost, port),
				privateKeyPath,
				stores,
				race.NewHub(),
			)
			if err != nil {
				return err
			}

			done := make(chan os.Signal, 1)
			signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

			log.Printf("Starting server on %s:%d", resolvedHost, port)
			if resolvedHost == "0.0.0.0" {
				ips := getLocalNetworkIPs()
				if len(ips) > 0 {
					log.Printf("Connect using: %v", ips)
				}
			}
			go func() {
				if err := s.ListenAndServe(); err != nil {
					log.Fatalln(err)
				}
			}()

			<-done

			log.Printf("Stopping SSH server on %s:%d", resolvedHost, port)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer func() { cancel() }()
			if err := s.Shutdown(ctx); err != nil {
				return err
			}

			return nil
		},
	}
)

func init() {
	RootCmd.PersistentFlags().BoolVar(&sshServerFlag, "ssh-server", false, "Serve as an SSH server")
	serveCmd.Flags().StringVarP(&privateKeyPath, "key", "k", "id_rsa", "path to the server key")
	serveCmd.Flags().StringVarP(&host, "host", "", "localhost", "address to serve on (localhost or network)")
	serveCmd.Flags().IntVarP(&port, "port", "p", port, "port to serve on")
	RootCmd.AddCommand(serveCmd)
}

func main() {
	flush := InitSentry()
	defer flush()

	if err := RootCmd.Execute(); err != nil {
		CaptureError(err)
		log.Fatal(err)
	}
}

func getLocalNetworkIPs() []string {
	var ips []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ips
	}

	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
			if ipNet.IP.To4() != nil {
				ips = append(ips, ipNet.IP.String())
			}
		}
	}

	return ips
}

func resolveHost(hostFlag string) (string, error) {
	switch hostFlag {
	case "localhost":
		return "localhost", nil
	case "network":
		return "0.0.0.0", nil
	default:
		return hostFlag, nil
	}
}
