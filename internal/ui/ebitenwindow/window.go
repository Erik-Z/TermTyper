package ebitenwindow

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	// baseFontSize is the font size at scale 1, in logical pixels.
	baseFontSize = 12
	// defaultScale is the initial zoom.
	defaultScale = 2
	minScale     = 1
	maxScale     = 6
	// defaultWindowWidth and defaultWindowHeight size the desktop window.
	defaultWindowWidth  = 1280
	defaultWindowHeight = 800
)

var (
	defaultForeground = color.RGBA{0xe6, 0xe6, 0xe6, 0xff}
	defaultBackground = color.RGBA{0x0f, 0x11, 0x17, 0xff}
)

// monoFont is DejaVu Sans Mono: broad Unicode coverage for the box drawing,
// blocks, arrows and symbols the TUI uses (Go Mono lacks many of them).
//
//go:embed fonts/DejaVuSansMono.ttf
var monoFont []byte

// Config wires one window to one terminal screen.
type Config struct {
	// Title is the window title.
	Title string
	// Screen is the terminal grid to render. It is required.
	Screen *Screen
	// OnInput, when set, receives the terminal bytes for keyboard input.
	OnInput func(p []byte)
	// OnResize, when set, is called whenever the grid size in cells changes.
	OnResize func(cols, rows int)
	// Done, when closed, makes the game return ebiten.Termination.
	Done <-chan struct{}
	// InitialScale is the font scale; 0 means defaultScale.
	InitialScale int
}

// Game is the Ebitengine game that draws a Screen and forwards input.
type Game struct {
	cfg    Config
	source *text.GoTextFaceSource
	face   *text.GoTextFace
	scale  int

	cellW, cellH float64
	viewW, viewH int
	lastCols     int
	lastRows     int
}

// NewGame prepares the font and returns a game for cfg. It does not open a
// window; pass the result to ebiten.RunGame (or Run below).
func NewGame(cfg Config) (*Game, error) {
	if cfg.Screen == nil {
		return nil, errors.New("ebitenwindow: nil screen")
	}
	source, err := text.NewGoTextFaceSource(bytes.NewReader(monoFont))
	if err != nil {
		return nil, fmt.Errorf("ebitenwindow: load monospace font: %w", err)
	}
	g := &Game{cfg: cfg, source: source}
	g.setScale(cfg.InitialScale)
	return g, nil
}

// setScale rebuilds the font face. Cell size is the font advance times the
// scale: the face is created at baseFontSize×scale, so its advance is the
// base advance scaled up.
func (g *Game) setScale(scale int) {
	if scale == 0 {
		scale = defaultScale
	}
	scale = min(max(scale, minScale), maxScale)
	g.scale = scale
	g.face = &text.GoTextFace{
		Source: g.source,
		Size:   baseFontSize * float64(scale),
	}
	advance, _ := text.Measure("M", g.face, 0)
	g.cellW = math.Max(1, math.Ceil(advance))
	metrics := g.face.Metrics()
	g.cellH = math.Max(1, math.Ceil(metrics.HAscent+metrics.HDescent))
}

// gridSize is how many cells fit in the drawable area at the current scale.
// It uses the size Layout reports (the real drawable), not the window size,
// which diverge on scaled displays.
func (g *Game) gridSize() (cols, rows int) {
	width, height := g.viewW, g.viewH
	if width <= 0 || height <= 0 {
		width, height = defaultWindowWidth, defaultWindowHeight
	}
	cols = max(int(float64(width)/g.cellW), 1)
	rows = max(int(float64(height)/g.cellH), 1)
	return cols, rows
}

// Update implements ebiten.Game.
func (g *Game) Update() error {
	select {
	case <-g.cfg.Done:
		return ebiten.Termination
	default:
	}

	mods := currentMods()
	// Zoom is on Ctrl so plain +/- still reach the typing test as input.
	if mods.ctrl && !mods.alt {
		switch {
		case inpututil.IsKeyJustPressed(ebiten.KeyEqual), inpututil.IsKeyJustPressed(ebiten.KeyNumpadAdd):
			g.setScale(g.scale + 1)
		case inpututil.IsKeyJustPressed(ebiten.KeyMinus), inpututil.IsKeyJustPressed(ebiten.KeyNumpadSubtract):
			g.setScale(g.scale - 1)
		case inpututil.IsKeyJustPressed(ebiten.KeyDigit0), inpututil.IsKeyJustPressed(ebiten.KeyNumpad0):
			g.setScale(defaultScale)
		}
	}

	if g.cfg.OnInput != nil {
		if input := readInput(); len(input) > 0 {
			g.cfg.OnInput(input)
		}
	}

	cols, rows := g.gridSize()
	if cols != g.lastCols || rows != g.lastRows {
		g.lastCols, g.lastRows = cols, rows
		g.cfg.Screen.Resize(cols, rows)
		if g.cfg.OnResize != nil {
			g.cfg.OnResize(cols, rows)
		}
	}
	return nil
}

// Draw implements ebiten.Game.
func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(defaultBackground)
	snap := g.cfg.Screen.Snapshot()

	for row := 0; row < snap.Rows; row++ {
		for col := 0; col < snap.Cols; {
			cell := snap.At(row, col)
			if cell.Width == 0 {
				col++
				continue
			}

			start := col
			fg, bg, attr := cell.Fg, cell.Bg, cell.Attr
			run := make([]string, 0, 16)
			for col < snap.Cols {
				next := snap.At(row, col)
				if next.Width == 0 {
					col++
					continue
				}
				if next.Fg != fg || next.Bg != bg || next.Attr != attr {
					break
				}
				run = append(run, string(next.Rune)+string(next.Comb))
				col++
			}
			g.drawRun(screen, row, start, run, fg, bg, attr)
		}
	}

	if snap.CursorVisible {
		// A terminal cursor is a block: fill the cell and invert its glyph.
		x := float64(snap.CursorX) * g.cellW
		y := float64(snap.CursorY) * g.cellH
		vector.DrawFilledRect(screen, float32(x), float32(y), float32(g.cellW), float32(g.cellH), defaultForeground, false)

		if cell := snap.At(snap.CursorY, snap.CursorX); cell.Width > 0 {
			op := &text.DrawOptions{}
			op.GeoM.Translate(x, y)
			op.ColorScale.ScaleWithColor(defaultBackground)
			text.Draw(screen, string(cell.Rune)+string(cell.Comb), g.face, op)
		}
	}
}

// drawRun draws consecutive cells starting at column col on row, all sharing
// one style. Each cell is drawn at its own grid position: drawing the run as
// one string would advance by the font advance and drift away from the grid.
func (g *Game) drawRun(dst *ebiten.Image, row, col int, cells []string, fg, bg Color, attr Attr) {
	x := float64(col) * g.cellW
	y := float64(row) * g.cellH
	width := float64(len(cells)) * g.cellW

	fgColor := resolveColor(fg, defaultForeground)
	bgColor := resolveColor(bg, defaultBackground)
	if attr&AttrReverse != 0 {
		fgColor, bgColor = bgColor, fgColor
	}

	if bg.Kind != ColorDefault || attr&AttrReverse != 0 {
		vector.DrawFilledRect(dst, float32(x), float32(y), float32(width), float32(g.cellH), bgColor, false)
	}

	for i, s := range cells {
		cellX := x + float64(i)*g.cellW

		op := &text.DrawOptions{}
		op.GeoM.Translate(cellX, y)
		op.ColorScale.ScaleWithColor(fgColor)
		if attr&AttrFaint != 0 && attr&AttrBold == 0 {
			op.ColorScale.ScaleAlpha(0.55)
		}
		text.Draw(dst, s, g.face, op)

		if attr&AttrBold != 0 {
			// text v2 has no bold face for a single font: a one pixel offset
			// double draw is a cheap approximation.
			bold := &text.DrawOptions{}
			bold.GeoM.Translate(cellX+1, y)
			bold.ColorScale.ScaleWithColor(fgColor)
			text.Draw(dst, s, g.face, bold)
		}
	}
	if attr&AttrUnderline != 0 {
		thickness := float32(max(1, g.scale))
		lineY := float32(y + g.cellH - float64(thickness))
		vector.DrawFilledRect(dst, float32(x), lineY, float32(width), thickness, fgColor, false)
	}
}

// Layout implements ebiten.Game: one logical pixel per window pixel. The size
// is kept for the grid calculation.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	g.viewW, g.viewH = max(outsideWidth, 1), max(outsideHeight, 1)
	return g.viewW, g.viewH
}
