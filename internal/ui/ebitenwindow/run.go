package ebitenwindow

import (
	"errors"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/hajimehoshi/ebiten/v2"
)

// Options configures Run.
type Options struct {
	// Title is the window title.
	Title string
	// Model is the Bubble Tea program to host.
	Model tea.Model
	// Cols and Rows are the initial terminal size in cells.
	Cols, Rows int
	// Scale is the font scale; 0 means the default.
	Scale int
	// WindowWidth and WindowHeight are the initial window size in pixels;
	// 0 means the default.
	WindowWidth, WindowHeight int
}

// Run hosts model in an Ebitengine window and blocks until either the window
// closes or the program exits. The program is headless: it reads terminal
// input from a pipe the window writes and renders ANSI into a pipe the window
// parses into a cell grid.
func Run(opts Options) error {
	if opts.Model == nil {
		return errors.New("ebitenwindow: nil model")
	}
	if opts.Cols <= 0 {
		opts.Cols = 80
	}
	if opts.Rows <= 0 {
		opts.Rows = 24
	}
	if opts.Title == "" {
		opts.Title = "TermTyper"
	}

	inputR, inputW := io.Pipe()
	outputR, outputW := io.Pipe()

	program := tea.NewProgram(opts.Model,
		tea.WithInput(inputR),
		tea.WithOutput(outputW),
		tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithWindowSize(opts.Cols, opts.Rows),
		tea.WithoutSignalHandler(),
	)

	screen := NewScreen(opts.Cols, opts.Rows)
	done := make(chan struct{})
	runErr := make(chan error, 1)

	go func() {
		_, err := program.Run()
		runErr <- err
		close(done)
		_ = outputW.Close()
	}()

	// stop ends the program if it is still running and waits for it.
	stop := func() {
		// Quit can block until the program's event loop reads it, so it runs
		// aside; Kill below cancels any send still waiting.
		go program.Quit()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			program.Kill()
			<-done
		}
	}

	// Parse the renderer's ANSI stream into the grid.
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := outputR.Read(buf)
			if n > 0 {
				screen.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	// Forward size changes. The channel is a one-slot mailbox: only the
	// latest size matters, so a busy program never blocks the render loop.
	sizes := make(chan tea.WindowSizeMsg, 1)
	go func() {
		for msg := range sizes {
			program.Send(msg)
		}
	}()

	// Queue keyboard bytes so Update never blocks on the program's reader.
	inputs := make(chan []byte, 64)
	go func() {
		for p := range inputs {
			if _, err := inputW.Write(p); err != nil {
				return
			}
		}
	}()

	game, err := NewGame(Config{
		Title:        opts.Title,
		Screen:       screen,
		InitialScale: opts.Scale,
		Done:         done,
		OnInput: func(p []byte) {
			select {
			case inputs <- p:
			default:
				// Dropping a keystroke beats freezing the window.
			}
		},
		OnResize: func(cols, rows int) {
			msg := tea.WindowSizeMsg{Width: cols, Height: rows}
			select {
			case sizes <- msg:
			default:
				select {
				case <-sizes:
				default:
				}
				select {
				case sizes <- msg:
				default:
				}
			}
		},
	})
	if err != nil {
		stop()
		_ = inputR.Close()
		_ = inputW.Close()
		close(inputs)
		_ = outputR.Close()
		_ = outputW.Close()
		close(sizes)
		return err
	}

	ebiten.SetWindowTitle(opts.Title)
	width, height := opts.WindowWidth, opts.WindowHeight
	if width <= 0 {
		width = defaultWindowWidth
	}
	if height <= 0 {
		height = defaultWindowHeight
	}
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	runGameErr := ebiten.RunGame(game)

	// If the window closed first, stop the program; if the program exited
	// first the game already returned Termination.
	stop()

	_ = inputR.Close()
	_ = inputW.Close()
	close(inputs)
	_ = outputR.Close()
	_ = outputW.Close()
	close(sizes)

	if runGameErr != nil && !errors.Is(runGameErr, ebiten.Termination) {
		return runGameErr
	}
	if err := <-runErr; err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return err
	}
	return nil
}
