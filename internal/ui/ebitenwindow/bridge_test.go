package ebitenwindow

import (
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// bridgeModel is a minimal TUI used to exercise the pipe bridge.
type bridgeModel struct {
	changed bool
}

func (m *bridgeModel) Init() tea.Cmd { return nil }

func (m *bridgeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "q":
			return m, tea.Quit
		case "x":
			m.changed = true
		}
	}
	return m, nil
}

func (m *bridgeModel) View() tea.View {
	content := "\x1b[1;31mhello\x1b[0m\nsecond line"
	if m.changed {
		content = "\x1b[32mchanged\x1b[0m"
	}
	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func screenText(s *Screen) string {
	snap := s.Snapshot()
	var b strings.Builder
	for row := 0; row < snap.Rows; row++ {
		for col := 0; col < snap.Cols; col++ {
			cell := snap.At(row, col)
			if cell.Width == 0 {
				continue
			}
			b.WriteRune(cell.Rune)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestRendererBridge runs a real Bubble Tea renderer into a Screen over the
// same pipe wiring the window uses, then checks the parsed grid and that
// forwarded keys reach the program.
func TestRendererBridge(t *testing.T) {
	inputR, inputW := io.Pipe()
	outputR, outputW := io.Pipe()

	program := tea.NewProgram(&bridgeModel{},
		tea.WithInput(inputR),
		tea.WithOutput(outputW),
		tea.WithColorProfile(colorprofile.TrueColor),
		tea.WithWindowSize(20, 4),
		tea.WithoutSignalHandler(),
	)

	done := make(chan struct{})
	go func() {
		_, _ = program.Run()
		close(done)
		_ = outputW.Close()
	}()

	screen := NewScreen(20, 4)
	parsed := make(chan struct{})
	go func() {
		defer close(parsed)
		buf := make([]byte, 4096)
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

	waitFor(t, "the first render", func() bool {
		text := screenText(screen)
		return strings.Contains(text, "hello") && strings.Contains(text, "second line")
	})

	snap := screen.Snapshot()
	if cell := snap.At(0, 0); cell.Fg != (Color{Kind: ColorANSI, Value: 1}) {
		t.Errorf("first cell color: got %+v, want red", cell.Fg)
	}
	if cell := snap.At(0, 0); cell.Attr&AttrBold == 0 {
		t.Errorf("first cell should be bold: %+v", cell)
	}

	// A key that changes the view exercises the renderer's diff output:
	// old cells must be erased and replaced, not just overwritten.
	if _, err := inputW.Write([]byte("x")); err != nil {
		t.Fatalf("write key: %v", err)
	}
	waitFor(t, "the updated render", func() bool {
		text := screenText(screen)
		return strings.Contains(text, "changed") && !strings.Contains(text, "hello")
	})

	if _, err := inputW.Write([]byte("q")); err != nil {
		t.Fatalf("write key: %v", err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("program did not quit after the forwarded key")
	}
	<-parsed

	// The renderer leaves the alternate screen on exit, which clears the grid.
	waitFor(t, "the alternate screen to close", func() bool {
		return strings.TrimSpace(screenText(screen)) == ""
	})
}
