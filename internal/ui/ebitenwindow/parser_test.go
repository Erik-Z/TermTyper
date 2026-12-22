package ebitenwindow

import (
	"strings"
	"testing"
)

// lines renders the grid as text, trimming trailing blanks and skipping the
// continuation cells of wide runes.
func lines(p *Parser) []string {
	out := make([]string, p.g.rows)
	for y := 0; y < p.g.rows; y++ {
		var b strings.Builder
		for x := 0; x < p.g.cols; x++ {
			cell := p.g.cells[y*p.g.cols+x]
			if cell.Width == 0 {
				continue
			}
			b.WriteRune(cell.Rune)
			for _, r := range cell.Comb {
				b.WriteRune(r)
			}
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

func TestParserLayout(t *testing.T) {
	tests := []struct {
		name  string
		cols  int
		rows  int
		input string
		want  []string
	}{
		{
			name:  "plain text",
			cols:  10,
			rows:  2,
			input: "hello",
			want:  []string{"hello", ""},
		},
		{
			name:  "carriage return and line feed",
			cols:  5,
			rows:  3,
			input: "a\r\nb",
			want:  []string{"a", "b", ""},
		},
		{
			name:  "cursor position",
			cols:  8,
			rows:  3,
			input: "abc\x1b[2;3HXY",
			want:  []string{"abc", "  XY", ""},
		},
		{
			name:  "cursor up down left right",
			cols:  5,
			rows:  3,
			input: "\x1b[3;5H*\x1b[1A-\x1b[2D+\x1b[1B_",
			want:  []string{"", "  + -", "   _*"},
		},
		{
			name:  "column move",
			cols:  8,
			rows:  1,
			input: "abcdef\x1b[3GZ",
			want:  []string{"abZdef"},
		},
		{
			name:  "erase to end of line",
			cols:  12,
			rows:  1,
			input: "hello world\x1b[6G\x1b[K",
			want:  []string{"hello"},
		},
		{
			name:  "erase whole line",
			cols:  8,
			rows:  2,
			input: "abc\r\ndef\x1b[1;2H\x1b[2K",
			want:  []string{"", "def"},
		},
		{
			name:  "erase to end of display",
			cols:  8,
			rows:  2,
			input: "abc\r\ndef\x1b[1;2H\x1b[J",
			want:  []string{"a", ""},
		},
		{
			name:  "insert characters",
			cols:  8,
			rows:  1,
			input: "abc\x1b[1;1H\x1b[2@X",
			want:  []string{"X abc"},
		},
		{
			name:  "delete characters",
			cols:  8,
			rows:  1,
			input: "abcdef\x1b[1;2H\x1b[2P",
			want:  []string{"adef"},
		},
		{
			name:  "erase characters",
			cols:  8,
			rows:  1,
			input: "abcdef\x1b[1;2H\x1b[3X",
			want:  []string{"a   ef"},
		},
		{
			name:  "tab stops",
			cols:  12,
			rows:  1,
			input: "a\tb",
			want:  []string{"a       b"},
		},
		{
			name:  "backspace",
			cols:  5,
			rows:  1,
			input: "ab\bX",
			want:  []string{"aX"},
		},
		{
			name:  "wrap at the last column",
			cols:  3,
			rows:  2,
			input: "abcd",
			want:  []string{"abc", "d"},
		},
		{
			name:  "wide rune takes two cells",
			cols:  6,
			rows:  1,
			input: "世x",
			want:  []string{"世x"},
		},
		{
			name:  "combining rune joins the previous cell",
			cols:  4,
			rows:  1,
			input: "e\u0301x",
			want:  []string{"e\u0301x"},
		},
		{
			name:  "osc title is skipped",
			cols:  8,
			rows:  1,
			input: "\x1b]0;title\x07ok",
			want:  []string{"ok"},
		},
		{
			name:  "dcs payload is skipped",
			cols:  8,
			rows:  1,
			input: "\x1bPq#0;2;0;0;0\x1b\\ok",
			want:  []string{"ok"},
		},
		{
			name:  "unknown private mode is skipped",
			cols:  8,
			rows:  1,
			input: "\x1b[?2026h\x1b[1;1Hok\x1b[?2026l",
			want:  []string{"ok"},
		},
		{
			name:  "alternate screen starts fresh",
			cols:  5,
			rows:  2,
			input: "abc\x1b[?1049h",
			want:  []string{"", ""},
		},
		{
			name:  "save and restore cursor",
			cols:  5,
			rows:  1,
			input: "ab\x1b7cd\x1b8X",
			want:  []string{"abXd"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser(tt.cols, tt.rows)
			p.Write([]byte(tt.input))
			got := lines(p)
			if len(got) != len(tt.want) {
				t.Fatalf("rows: got %d, want %d", len(got), len(tt.want))
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("row %d: got %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestParserSGR(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Cell
	}{
		{
			name:  "reset clears everything",
			input: "\x1b[1;31;44m\x1b[0mX",
			want:  Cell{Rune: 'X', Width: 1},
		},
		{
			name:  "bold and basic colors",
			input: "\x1b[1;31;44mX",
			want: Cell{
				Rune: 'X', Width: 1, Attr: AttrBold,
				Fg: Color{Kind: ColorANSI, Value: 1},
				Bg: Color{Kind: ColorANSI, Value: 4},
			},
		},
		{
			name:  "bright colors",
			input: "\x1b[91;104mX",
			want: Cell{
				Rune: 'X', Width: 1,
				Fg: Color{Kind: ColorANSI, Value: 9},
				Bg: Color{Kind: ColorANSI, Value: 12},
			},
		},
		{
			name:  "256 color",
			input: "\x1b[38;5;196;48;5;21mX",
			want: Cell{
				Rune: 'X', Width: 1,
				Fg: Color{Kind: ColorANSI256, Value: 196},
				Bg: Color{Kind: ColorANSI256, Value: 21},
			},
		},
		{
			name:  "true color",
			input: "\x1b[38;2;10;20;30;48;2;40;50;60mX",
			want: Cell{
				Rune: 'X', Width: 1,
				Fg: Color{Kind: ColorRGB, Value: 0x0a141e},
				Bg: Color{Kind: ColorRGB, Value: 0x28323c},
			},
		},
		{
			name:  "attributes",
			input: "\x1b[2;3;4;7mX",
			want: Cell{
				Rune: 'X', Width: 1,
				Attr: AttrFaint | AttrItalic | AttrUnderline | AttrReverse,
			},
		},
		{
			name:  "attribute off codes",
			input: "\x1b[1;2;3;4;7m\x1b[22;23;24;27mX",
			want:  Cell{Rune: 'X', Width: 1},
		},
		{
			name:  "colon underline style stays underline",
			input: "\x1b[4:3mX",
			want:  Cell{Rune: 'X', Width: 1, Attr: AttrUnderline},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewParser(4, 1)
			p.Write([]byte(tt.input))
			got := p.g.cells[0]
			if got.Rune != tt.want.Rune || got.Width != tt.want.Width || got.Attr != tt.want.Attr ||
				got.Fg != tt.want.Fg || got.Bg != tt.want.Bg {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestParserSplitWrites feeds a stream one byte at a time: UTF-8 runes and
// escape sequences must survive arbitrary chunk boundaries.
func TestParserSplitWrites(t *testing.T) {
	input := "héllo\x1b[31m世\x1b[0m!"
	p := NewParser(12, 1)
	for i := 0; i < len(input); i++ {
		p.Write([]byte{input[i]})
	}
	if got := lines(p)[0]; got != "héllo世!" {
		t.Errorf("got %q, want %q", got, "héllo世!")
	}
	if got := p.g.cells[5].Fg; got != (Color{Kind: ColorANSI, Value: 1}) {
		t.Errorf("wide rune color: got %+v", got)
	}
}

func TestParserResizeKeepsContent(t *testing.T) {
	p := NewParser(4, 2)
	p.Write([]byte("ab\r\ncd"))
	p.Resize(6, 3)
	got := lines(p)
	want := []string{"ab", "cd", ""}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: got %q, want %q", i, got[i], want[i])
		}
	}
	if p.g.cols != 6 || p.g.rows != 3 {
		t.Errorf("size: got %dx%d", p.g.cols, p.g.rows)
	}
}

func TestScreenSnapshot(t *testing.T) {
	s := NewScreen(5, 2)
	s.Write([]byte("hi\x1b[?25l"))
	snap := s.Snapshot()
	if got := snap.At(0, 0).Rune; got != 'h' {
		t.Errorf("cell: got %q", got)
	}
	if snap.CursorVisible {
		t.Error("cursor should be hidden")
	}
	// The snapshot is a copy: later writes must not change it.
	s.Write([]byte("\x1b[1;1HX"))
	if got := snap.At(0, 0).Rune; got != 'h' {
		t.Errorf("snapshot mutated: got %q", got)
	}
	if got := s.Snapshot().At(0, 0).Rune; got != 'X' {
		t.Errorf("screen: got %q", got)
	}
}
