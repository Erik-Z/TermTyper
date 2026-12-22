package ebitenwindow

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// runeWidth is the number of cells r occupies: 0 for combining runes, 2 for
// wide (East Asian) runes and 1 otherwise. Wide runes are approximated: the
// grid reserves two cells for them and the renderer draws the glyph once.
func runeWidth(r rune) int {
	switch w := runewidth.RuneWidth(r); {
	case w <= 0:
		return 0
	case w > 2:
		return 1
	default:
		return w
	}
}

type parseState uint8

const (
	stateGround parseState = iota
	stateEscape
	stateCSI
	stateOSC
	stateString
	stateStringEscape
	stateCharset
)

// Parser turns the ANSI/Unicode stream a terminal renderer produces into a
// cell grid. It is not safe for concurrent use; Screen serializes it.
type Parser struct {
	g *grid

	state parseState

	csiParams  []byte
	csiInter   []byte
	csiPrivate byte

	utf8buf [utf8.UTFMax]byte
	utf8n   int
}

// NewParser returns a parser writing into an empty cols×rows grid.
func NewParser(cols, rows int) *Parser {
	return &Parser{g: newGrid(cols, rows)}
}

// Resize changes the grid size in cells.
func (p *Parser) Resize(cols, rows int) {
	p.g.resize(cols, rows)
}

// Write feeds bytes to the parser. Bytes may split UTF-8 runes or escape
// sequences anywhere; the parser keeps that state between calls.
func (p *Parser) Write(b []byte) {
	for _, c := range b {
		p.writeByte(c)
	}
}

func (p *Parser) writeByte(b byte) {
	if b == 0x1b || (b < 0x20 && p.utf8n > 0) {
		p.utf8n = 0
	}

	switch p.state {
	case stateGround:
		p.ground(b)
	case stateEscape:
		p.escape(b)
	case stateCSI:
		p.csi(b)
	case stateOSC, stateString:
		switch b {
		case 0x07:
			if p.state == stateOSC {
				p.state = stateGround
			}
		case 0x1b:
			p.state = stateStringEscape
		}
	case stateStringEscape:
		if b == '\\' {
			p.state = stateGround
		} else if b != 0x1b {
			// Malformed string terminator: drop back to ground rather than
			// leaking the payload onto the screen.
			p.state = stateGround
		}
	case stateCharset:
		p.state = stateGround
	}
}

func (p *Parser) ground(b byte) {
	switch b {
	case 0x1b:
		p.state = stateEscape
	case '\n', '\v', '\f':
		p.g.lineFeed()
	case '\r':
		p.g.x = 0
		p.g.wrapPending = false
	case '\b':
		p.g.backspace()
	case '\t':
		p.g.tab()
	case 0x00, 0x07:
		// NUL and BEL have nothing to draw.
	default:
		if b < 0x20 {
			return
		}
		p.utf8Byte(b)
	}
}

func (p *Parser) escape(b byte) {
	p.state = stateGround
	switch b {
	case '[':
		p.state = stateCSI
		p.csiParams = p.csiParams[:0]
		p.csiInter = p.csiInter[:0]
		p.csiPrivate = 0
	case ']':
		p.state = stateOSC
	case 'P', 'X', '^', '_':
		p.state = stateString
	case '7':
		p.g.save()
	case '8':
		p.g.restore()
	case 'D':
		p.g.lineFeed()
	case 'M':
		p.g.reverseIndex()
	case 'E':
		p.g.x = 0
		p.g.lineFeed()
	case 'c':
		p.g.reset()
	case '(', ')', '*', '+', '-', '.', '/', '#':
		p.state = stateCharset
	}
}

func (p *Parser) csi(b byte) {
	switch {
	case b >= 0x40 && b <= 0x7e:
		p.dispatchCSI(b)
		p.state = stateGround
	case b >= 0x20 && b <= 0x2f:
		p.csiInter = append(p.csiInter, b)
	case b >= 0x30 && b <= 0x3f:
		if len(p.csiParams) == 0 && b >= 0x3c && b <= 0x3f {
			p.csiPrivate = b
			return
		}
		p.csiParams = append(p.csiParams, b)
	}
}

func (p *Parser) dispatchCSI(final byte) {
	params := parseParams(p.csiParams)
	switch final {
	case 'H', 'f':
		p.g.moveTo(paramAt(params, 1, 1)-1, paramAt(params, 0, 1)-1)
	case 'A':
		p.g.moveUp(paramAt(params, 0, 1))
	case 'B':
		p.g.moveDown(paramAt(params, 0, 1))
	case 'C':
		p.g.moveRight(paramAt(params, 0, 1))
	case 'D':
		p.g.moveLeft(paramAt(params, 0, 1))
	case 'E':
		p.g.x = 0
		p.g.moveDown(paramAt(params, 0, 1))
	case 'F':
		p.g.x = 0
		p.g.moveUp(paramAt(params, 0, 1))
	case 'G', '`':
		p.g.moveTo(paramAt(params, 0, 1)-1, p.g.y)
	case 'd':
		p.g.moveTo(p.g.x, paramAt(params, 0, 1)-1)
	case 'J':
		p.g.eraseDisplay(paramAt(params, 0, 0))
	case 'K':
		p.g.eraseLine(paramAt(params, 0, 0))
	case 'X':
		p.g.eraseChars(paramAt(params, 0, 1))
	case 'P':
		p.g.deleteChars(paramAt(params, 0, 1))
	case '@':
		p.g.insertChars(paramAt(params, 0, 1))
	case 'L':
		p.g.insertLines(paramAt(params, 0, 1))
	case 'M':
		p.g.deleteLines(paramAt(params, 0, 1))
	case 'S':
		p.g.scrollUp(paramAt(params, 0, 1))
	case 'T':
		p.g.scrollDown(paramAt(params, 0, 1))
	case 'm':
		p.sgr()
	case 'h', 'l':
		p.setModes(params, final == 'h')
	case 's':
		p.g.save()
	case 'u':
		p.g.restore()
	}
}

// setModes handles DEC private modes we care about; everything else (mouse,
// bracketed paste, synchronized updates, keyboard protocols) is ignored.
func (p *Parser) setModes(params []int, on bool) {
	if p.csiPrivate != '?' {
		return
	}
	for _, mode := range params {
		switch mode {
		case 25:
			p.g.cursorVisible = on
		case 47, 1047, 1049:
			// Entering or leaving the alternate screen starts a fresh
			// buffer. The renderer repaints it immediately after.
			p.g.clear()
		}
	}
}

func (p *Parser) sgr() {
	nums := sgrParams(p.csiParams)
	for i := 0; i < len(nums); i++ {
		n := nums[i]
		switch {
		case n == 0:
			p.g.fg, p.g.bg = Color{}, Color{}
			p.g.attr = 0
		case n == 1:
			p.g.attr |= AttrBold
		case n == 2:
			p.g.attr |= AttrFaint
		case n == 3:
			p.g.attr |= AttrItalic
		case n == 4:
			p.g.attr |= AttrUnderline
		case n == 7:
			p.g.attr |= AttrReverse
		case n == 22:
			p.g.attr &^= AttrBold | AttrFaint
		case n == 23:
			p.g.attr &^= AttrItalic
		case n == 24:
			p.g.attr &^= AttrUnderline
		case n == 27:
			p.g.attr &^= AttrReverse
		case n == 39:
			p.g.fg = Color{}
		case n == 49:
			p.g.bg = Color{}
		case n >= 30 && n <= 37:
			p.g.fg = Color{Kind: ColorANSI, Value: uint32(n - 30)}
		case n >= 40 && n <= 47:
			p.g.bg = Color{Kind: ColorANSI, Value: uint32(n - 40)}
		case n >= 90 && n <= 97:
			p.g.fg = Color{Kind: ColorANSI, Value: uint32(n - 90 + 8)}
		case n >= 100 && n <= 107:
			p.g.bg = Color{Kind: ColorANSI, Value: uint32(n - 100 + 8)}
		case n == 38 || n == 48 || n == 58:
			clr, consumed := extendedColor(nums[i:])
			i += consumed
			switch n {
			case 38:
				p.g.fg = clr
			case 48:
				p.g.bg = clr
			}
		}
	}
}

// extendedColor decodes the parameters after SGR 38/48/58 and returns how
// many of them it consumed.
func extendedColor(nums []int) (Color, int) {
	if len(nums) < 2 {
		return Color{}, len(nums) - 1
	}
	switch nums[1] {
	case 5:
		if len(nums) < 3 {
			return Color{}, len(nums) - 1
		}
		return Color{Kind: ColorANSI256, Value: uint32(clampByte(nums[2]))}, 2
	case 2:
		if len(nums) < 5 {
			return Color{}, len(nums) - 1
		}
		r, g, b := clampByte(nums[2]), clampByte(nums[3]), clampByte(nums[4])
		return Color{Kind: ColorRGB, Value: uint32(r)<<16 | uint32(g)<<8 | uint32(b)}, 4
	}
	return Color{}, 1
}

func clampByte(n int) int {
	return min(max(n, 0), 255)
}

// sgrParams flattens the raw SGR parameters. Colon sub-parameters (as in
// 4:3 or 38:2::r:g:b) are folded into the sequence for extended colors and
// reduced to their first number otherwise.
func sgrParams(raw []byte) []int {
	if len(raw) == 0 {
		return []int{0}
	}
	var nums []int
	for _, token := range strings.Split(string(raw), ";") {
		if !strings.Contains(token, ":") {
			nums = append(nums, atoi(token))
			continue
		}
		sub := strings.Split(token, ":")
		head := atoi(sub[0])
		if head != 38 && head != 48 && head != 58 {
			nums = append(nums, head)
			continue
		}
		for _, s := range sub {
			if s == "" {
				continue
			}
			nums = append(nums, atoi(s))
		}
	}
	return nums
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func parseParams(raw []byte) []int {
	if len(raw) == 0 {
		return nil
	}
	parts := strings.Split(string(raw), ";")
	params := make([]int, len(parts))
	for i, part := range parts {
		params[i] = atoi(part)
	}
	return params
}

// paramAt returns the i-th parameter, or def when it is missing or zero
// (terminals treat both as "use the default").
func paramAt(params []int, i, def int) int {
	if i >= len(params) || params[i] == 0 {
		return def
	}
	return params[i]
}

// utf8Byte accumulates one byte of a UTF-8 sequence and writes the rune once
// it is complete.
func (p *Parser) utf8Byte(b byte) {
	if p.utf8n == 0 && b < utf8.RuneSelf {
		p.g.put(rune(b))
		return
	}
	p.utf8buf[p.utf8n] = b
	p.utf8n++
	if !utf8.FullRune(p.utf8buf[:p.utf8n]) && p.utf8n < utf8.UTFMax {
		return
	}
	r, _ := utf8.DecodeRune(p.utf8buf[:p.utf8n])
	p.g.put(r)
	p.utf8n = 0
}
