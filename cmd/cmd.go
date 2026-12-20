package cmd

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"termtyper/database"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	"charm.land/wish/v2/bubbletea"
	lm "charm.land/wish/v2/logging"
	"charm.land/wish/v2/ratelimiter"
	"github.com/charmbracelet/colorprofile"
	"github.com/muesli/termenv"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"golang.org/x/time/rate"
)

// TODO: Use the test history to show users their progress over time. Maybe add some basic analytics, like average WPM over the past x number of tests.
// TODO: Add a really good readme.md with screenshots, gifs, and maybe even a demo video. The readme should also include instructions on how to use the software.
// TODO: User settings when user changes the display name, the entire form shifts to the left. Fix.
// TODO: Test History, a full page cuts off the bottom of the border.

var (
	host           = "localhost"
	port           = 22222
	privateKeyPath string
)

type Session struct {
	mu            sync.Mutex
	User          *database.ApplicationUser
	RemoteAddr    string
	Authenticated bool
	LastActivity  time.Time
}

// newGuestUser returns a guest identity with its own config, so a guest's
// settings never mutate the shared default.
func newGuestUser() *database.ApplicationUser {
	config := database.DefaultConfig
	return &database.ApplicationUser{
		Id:       -1,
		Username: "Guest",
		Config:   &config,
	}
}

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

			p := tea.NewProgram(
				initModel(
					resolveColorProfile(termenv.ColorProfile(), os.Environ()),
					termenv.ForegroundColor(),
					termWidth, termHeight,
					&Session{
						LastActivity: time.Now(),
						User:         newGuestUser(),
					},
					stores,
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

			s, err := wish.NewServer(
				wish.WithAddress(fmt.Sprintf("%s:%d", resolvedHost, port)),
				wish.WithHostKeyPath(privateKeyPath),
				wish.WithMiddleware(
					bubbletea.MiddlewareWithProgramHandler(programHandler(stores)),
					activeterm.Middleware(),
					ratelimiter.Middleware(ratelimiter.NewRateLimiter(rate.Limit(1), 3, 1024)),
					lm.Middleware(),
				),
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

// programHandler builds the tea program for one SSH session. It is wish's
// default handler, except that on Windows the output is wrapped to compensate
// for the pty's newline translation (see columnPreservingWriter).
func programHandler(stores database.Stores) bubbletea.ProgramHandler {
	return func(s ssh.Session) *tea.Program {
		defer RecoverSession()
		finish := TraceSession(s.RemoteAddr().String())
		defer finish()

		m, opts := teaHandler(stores, s)
		opts = append(opts, bubbletea.MakeOptions(s)...)
		if runtime.GOOS == "windows" {
			opts = append(opts, tea.WithOutput(newColumnPreservingWriter(s)))
		}
		return tea.NewProgram(m, opts...)
	}
}

func teaHandler(stores database.Stores, s ssh.Session) (tea.Model, []tea.ProgramOption) {
	pty, _, ok := s.Pty()
	width, height := windowSize(pty.Window)

	envs := s.Environ()
	if ok {
		envs = append(envs, "TERM="+pty.Term)
	}

	// The SSH session is not a TTY file, so bubbletea would detect no color
	// support. The client's environment is the truth here. wish does this for
	// Unix sessions but not on Windows, so do it ourselves on every platform.
	profile := colorprofile.Env(envs)

	sess := &Session{
		RemoteAddr:   s.RemoteAddr().String(),
		LastActivity: time.Now(),
		User:         newGuestUser(),
	}

	m := initModel(
		termenvProfile(profile),
		termenv.ANSIWhite,
		width,
		height,
		sess,
		stores,
	)

	return m, []tea.ProgramOption{tea.WithColorProfile(profile)}
}

// windowSize returns the client's terminal size, falling back to a sane
// default when the client did not report one.
func windowSize(win ssh.Window) (int, int) {
	width, height := 80, 24
	if win.Width > 0 {
		width = win.Width
	}
	if win.Height > 0 {
		height = win.Height
	}
	return width, height
}

// termenvProfile maps a detected client color profile onto termenv.
func termenvProfile(p colorprofile.Profile) termenv.Profile {
	switch p {
	case colorprofile.TrueColor:
		return termenv.TrueColor
	case colorprofile.ANSI256:
		return termenv.ANSI256
	case colorprofile.ANSI:
		return termenv.ANSI
	default:
		return termenv.Ascii
	}
}
