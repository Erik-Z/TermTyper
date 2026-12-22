// Package ebitenwindow hosts TermTyper's terminal UI inside an Ebitengine
// window. It parses the ANSI/Unicode stream that the Bubble Tea renderer
// writes, draws the resulting cell grid with a bundled monospace font and
// forwards keyboard input back to the program as terminal key sequences.
package ebitenwindow

import (
	"sync"
)

// ColorKind says how a Color value is interpreted.
type ColorKind uint8

const (
	// ColorDefault means the terminal's default foreground or background.
	ColorDefault ColorKind = iota
	// ColorANSI is one of the 16 basic ANSI colors (0-15).
	ColorANSI
	// ColorANSI256 is an xterm 256-color palette index.
	ColorANSI256
	// ColorRGB is a 24-bit color stored as 0xRRGGBB.
	ColorRGB
)

// Color is one SGR color: a palette entry or a direct RGB value.
type Color struct {
	Kind  ColorKind
	Value uint32
}

// Attr is a bit set of text attributes.
type Attr uint8

const (
	// AttrBold is SGR 1.
	AttrBold Attr = 1 << iota
	// AttrFaint is SGR 2.
	AttrFaint
	// AttrItalic is SGR 3.
	AttrItalic
	// AttrUnderline is SGR 4.
	AttrUnderline
	// AttrReverse is SGR 7.
	AttrReverse
)

// Cell is one character cell of the terminal grid.
type Cell struct {
	// Rune is the cell's base rune. It is ' ' for blanks and for the
	// continuation cell of a wide rune.
	Rune rune
	// Comb holds combining runes attached to Rune.
	Comb []rune
	// Width is 1 for a normal cell, 2 for the leading half of a wide rune
	// and 0 for its continuation cell.
	Width uint8
	// Fg and Bg are the colors in effect when the cell was written.
	Fg, Bg Color
	// Attr is the attribute set in effect when the cell was written.
	Attr Attr
}

func blankCell() Cell {
	return Cell{Rune: ' ', Width: 1}
}

// grid is the mutable terminal screen the parser writes to. It is not safe
// for concurrent use; Screen guards it with a mutex.
type grid struct {
	cols, rows int
	cells      []Cell

	x, y int
	fg   Color
	bg   Color
	attr Attr

	savedX, savedY int
	cursorVisible  bool
	wrapPending    bool
}

func newGrid(cols, rows int) *grid {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	g := &grid{cols: cols, rows: rows, cursorVisible: true}
	g.cells = make([]Cell, cols*rows)
	g.clear()
	return g
}

// clear blanks the screen and homes the cursor, keeping colors and size.
func (g *grid) clear() {
	for i := range g.cells {
		g.cells[i] = blankCell()
	}
	g.x, g.y = 0, 0
	g.wrapPending = false
}

// reset is a full terminal reset (ESC c).
func (g *grid) reset() {
	g.clear()
	g.fg, g.bg = Color{}, Color{}
	g.attr = 0
	g.savedX, g.savedY = 0, 0
	g.cursorVisible = true
}

// resize changes the grid dimensions, keeping the overlapping content.
func (g *grid) resize(cols, rows int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	if cols == g.cols && rows == g.rows {
		return
	}
	next := make([]Cell, cols*rows)
	for i := range next {
		next[i] = blankCell()
	}
	copyCols := min(cols, g.cols)
	copyRows := min(rows, g.rows)
	for y := 0; y < copyRows; y++ {
		copy(next[y*cols:y*cols+copyCols], g.cells[y*g.cols:y*g.cols+copyCols])
	}
	g.cols, g.rows, g.cells = cols, rows, next
	g.x = min(g.x, cols-1)
	g.y = min(g.y, rows-1)
	g.wrapPending = false
}

func (g *grid) at(x, y int) *Cell {
	if x < 0 || x >= g.cols || y < 0 || y >= g.rows {
		return nil
	}
	return &g.cells[y*g.cols+x]
}

// blank is the cell erase operations write: a space in the current
// background, like a real terminal.
func (g *grid) blank() Cell {
	return Cell{Rune: ' ', Width: 1, Bg: g.bg}
}

// clearCell blanks one cell, also clearing the other half of a wide rune.
func (g *grid) clearCell(idx int) {
	c := &g.cells[idx]
	if c.Width == 2 && idx+1 < len(g.cells) {
		g.cells[idx+1] = blankCell()
	}
	if c.Width == 0 && idx > 0 && g.cells[idx-1].Width == 2 {
		g.cells[idx-1] = blankCell()
	}
	g.cells[idx] = blankCell()
}

// put writes one printable rune at the cursor and advances it.
func (g *grid) put(r rune) {
	width := runeWidth(r)
	if width == 0 {
		g.combine(r)
		return
	}
	if g.wrapPending {
		g.x = 0
		g.lineFeed()
	}
	if g.x+width > g.cols {
		g.x = 0
		g.lineFeed()
	}
	g.clearCell(g.y*g.cols + g.x)
	if width == 2 && g.x+1 < g.cols {
		g.clearCell(g.y*g.cols + g.x + 1)
	}

	cell := Cell{Rune: r, Width: uint8(width), Fg: g.fg, Bg: g.bg, Attr: g.attr}
	g.cells[g.y*g.cols+g.x] = cell
	if width == 2 && g.x+1 < g.cols {
		g.cells[g.y*g.cols+g.x+1] = Cell{Rune: ' ', Width: 0, Fg: g.fg, Bg: g.bg}
	}

	g.x += width
	if g.x >= g.cols {
		g.x = g.cols - 1
		g.wrapPending = true
	}
}

// combine attaches a zero-width rune to the cell before the cursor. The
// combining slice is copied so snapshots never share it with the parser.
func (g *grid) combine(r rune) {
	if g.x == 0 && g.y == 0 {
		return
	}
	x := g.x
	y := g.y
	if x == 0 {
		y--
		x = g.cols
	}
	idx := y*g.cols + x - 1
	if g.cells[idx].Width == 0 && idx > 0 {
		idx--
	}
	cell := &g.cells[idx]
	cell.Comb = append(append([]rune(nil), cell.Comb...), r)
}

func (g *grid) lineFeed() {
	g.wrapPending = false
	g.y++
	if g.y >= g.rows {
		g.scrollUp(1)
		g.y = g.rows - 1
	}
}

func (g *grid) reverseIndex() {
	g.wrapPending = false
	g.y--
	if g.y < 0 {
		g.scrollDown(1)
		g.y = 0
	}
}

func (g *grid) backspace() {
	g.wrapPending = false
	if g.x > 0 {
		g.x--
	}
}

func (g *grid) tab() {
	g.wrapPending = false
	next := (g.x/8 + 1) * 8
	g.x = min(next, g.cols-1)
}

func (g *grid) moveTo(x, y int) {
	g.x = min(max(x, 0), g.cols-1)
	g.y = min(max(y, 0), g.rows-1)
	g.wrapPending = false
}

func (g *grid) moveUp(n int) {
	g.moveTo(g.x, g.y-max(n, 1))
}

func (g *grid) moveDown(n int) {
	g.moveTo(g.x, g.y+max(n, 1))
}

func (g *grid) moveRight(n int) {
	g.moveTo(g.x+max(n, 1), g.y)
}

func (g *grid) moveLeft(n int) {
	g.moveTo(g.x-max(n, 1), g.y)
}

func (g *grid) save() {
	g.savedX, g.savedY = g.x, g.y
}

func (g *grid) restore() {
	g.moveTo(g.savedX, g.savedY)
}

func (g *grid) scrollUp(n int) {
	if n <= 0 {
		return
	}
	n = min(n, g.rows)
	copy(g.cells, g.cells[n*g.cols:])
	for i := (g.rows - n) * g.cols; i < len(g.cells); i++ {
		g.cells[i] = blankCell()
	}
}

func (g *grid) scrollDown(n int) {
	if n <= 0 {
		return
	}
	n = min(n, g.rows)
	copy(g.cells[n*g.cols:], g.cells[:(g.rows-n)*g.cols])
	for i := 0; i < n*g.cols; i++ {
		g.cells[i] = blankCell()
	}
}

func (g *grid) eraseRange(from, to int) {
	from = min(max(from, 0), len(g.cells))
	to = min(max(to, from), len(g.cells))
	for i := from; i < to; i++ {
		g.cells[i] = g.blank()
	}
}

func (g *grid) eraseDisplay(mode int) {
	switch mode {
	case 0:
		g.eraseRange(g.y*g.cols+g.x, len(g.cells))
	case 1:
		g.eraseRange(0, g.y*g.cols+g.x+1)
	default: // 2 and 3
		g.eraseRange(0, len(g.cells))
	}
}

func (g *grid) eraseLine(mode int) {
	start := g.y * g.cols
	switch mode {
	case 0:
		g.eraseRange(start+g.x, start+g.cols)
	case 1:
		g.eraseRange(start, start+g.x+1)
	default: // 2
		g.eraseRange(start, start+g.cols)
	}
}

func (g *grid) eraseChars(n int) {
	n = min(max(n, 1), g.cols-g.x)
	g.eraseRange(g.y*g.cols+g.x, g.y*g.cols+g.x+n)
}

func (g *grid) deleteChars(n int) {
	n = min(max(n, 1), g.cols-g.x)
	row := g.y * g.cols
	copy(g.cells[row+g.x:row+g.cols-n], g.cells[row+g.x+n:row+g.cols])
	for i := row + g.cols - n; i < row+g.cols; i++ {
		g.cells[i] = g.blank()
	}
}

func (g *grid) insertChars(n int) {
	n = min(max(n, 1), g.cols-g.x)
	row := g.y * g.cols
	copy(g.cells[row+g.x+n:row+g.cols], g.cells[row+g.x:row+g.cols-n])
	for i := row + g.x; i < row+g.x+n; i++ {
		g.cells[i] = g.blank()
	}
}

func (g *grid) insertLines(n int) {
	n = min(max(n, 1), g.rows-g.y)
	copy(g.cells[(g.y+n)*g.cols:], g.cells[g.y*g.cols:(g.rows-n)*g.cols])
	for i := g.y * g.cols; i < (g.y+n)*g.cols; i++ {
		g.cells[i] = blankCell()
	}
}

func (g *grid) deleteLines(n int) {
	n = min(max(n, 1), g.rows-g.y)
	copy(g.cells[g.y*g.cols:], g.cells[(g.y+n)*g.cols:])
	for i := (g.rows - n) * g.cols; i < len(g.cells); i++ {
		g.cells[i] = blankCell()
	}
}

// Snapshot is an immutable copy of the screen at one moment, safe to read
// from the rendering goroutine while the parser keeps writing.
type Snapshot struct {
	Cols, Rows    int
	Cells         []Cell
	CursorX       int
	CursorY       int
	CursorVisible bool
}

// At returns the cell at column col, row row. Out-of-range reads return a
// blank cell.
func (s Snapshot) At(row, col int) Cell {
	if row < 0 || row >= s.Rows || col < 0 || col >= s.Cols {
		return blankCell()
	}
	return s.Cells[row*s.Cols+col]
}

// Screen is a concurrent-safe terminal screen: the parser writes ANSI bytes
// from one goroutine while the window reads snapshots from another.
type Screen struct {
	mu     sync.Mutex
	parser *Parser
}

// NewScreen returns an empty screen with the given size in cells.
func NewScreen(cols, rows int) *Screen {
	return &Screen{parser: NewParser(cols, rows)}
}

// Write feeds raw terminal output to the parser.
func (s *Screen) Write(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parser.Write(p)
}

// Resize changes the screen size in cells.
func (s *Screen) Resize(cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parser.Resize(cols, rows)
}

// Size returns the screen size in cells.
func (s *Screen) Size() (cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parser.g.cols, s.parser.g.rows
}

// Snapshot copies the current screen for rendering.
func (s *Screen) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parser.snapshot()
}

func (p *Parser) snapshot() Snapshot {
	g := p.g
	snap := Snapshot{
		Cols:          g.cols,
		Rows:          g.rows,
		Cells:         make([]Cell, len(g.cells)),
		CursorX:       g.x,
		CursorY:       g.y,
		CursorVisible: g.cursorVisible,
	}
	copy(snap.Cells, g.cells)
	return snap
}
