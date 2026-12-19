package cmd

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// columnPreservingWriter compensates for the SSH pty writer, which rewrites
// every bare \n as \r\n. On Windows the bubbletea renderer assumes a bare \n
// keeps the cursor column, so after each rewritten newline this writer moves
// the cursor back to where the renderer expects it. Without this, centered
// layouts drift and leave stale fragments on screen.
type columnPreservingWriter struct {
	w    io.Writer
	col  int
	prev byte
}

func newColumnPreservingWriter(w io.Writer) io.Writer {
	return &columnPreservingWriter{w: w}
}

func (c *columnPreservingWriter) Write(p []byte) (int, error) {
	var out bytes.Buffer

	for i := 0; i < len(p); {
		b := p[i]
		switch {
		case b == 0x1b:
			i = c.copyEscape(p, i, &out)

		case b == '\n':
			out.WriteByte('\n')
			precededByCR := (i == 0 && c.prev == '\r') || (i > 0 && p[i-1] == '\r')
			if !precededByCR && c.col > 0 {
				// The pty will turn this into CRLF; restore the column the
				// renderer believes it is on.
				fmt.Fprintf(&out, "\x1b[%dC", c.col)
			}
			i++

		case b == '\r':
			c.col = 0
			out.WriteByte(b)
			i++

		case b == '\b':
			if c.col > 0 {
				c.col--
			}
			out.WriteByte(b)
			i++

		case b == '\t':
			c.col = (c.col/8 + 1) * 8
			out.WriteByte(b)
			i++

		default:
			r, size := utf8.DecodeRune(p[i:])
			if r < 0x20 {
				out.WriteByte(b)
				i++
				continue
			}
			c.col += runewidth.RuneWidth(r)
			out.Write(p[i : i+size])
			i += size
		}
	}

	if len(p) > 0 {
		c.prev = p[len(p)-1]
	}

	_, err := c.w.Write(out.Bytes())
	return len(p), err
}

// copyEscape copies one escape sequence to out, updates the tracked column for
// cursor-movement sequences, and returns the index after it.
func (c *columnPreservingWriter) copyEscape(p []byte, i int, out *bytes.Buffer) int {
	if i+1 >= len(p) {
		out.WriteByte(p[i])
		return i + 1
	}

	switch p[i+1] {
	case '[':
		j := i + 2
		for j < len(p) && p[j] >= 0x20 && p[j] <= 0x3f {
			j++
		}
		if j >= len(p) {
			out.Write(p[i:])
			return len(p)
		}

		params := string(p[i+2 : j])
		switch p[j] {
		case 'H', 'f':
			parts := strings.Split(params, ";")
			if len(parts) >= 2 {
				c.col = parseNum(parts[1], 1) - 1
			} else {
				c.col = 0
			}
		case 'G':
			c.col = parseNum(params, 1) - 1
		case 'C':
			c.col += parseNum(params, 1)
		case 'D':
			c.col -= parseNum(params, 1)
			if c.col < 0 {
				c.col = 0
			}
		}
		out.Write(p[i : j+1])
		return j + 1

	case ']':
		j := i + 2
		for j < len(p) && p[j] != 0x07 {
			j++
		}
		if j < len(p) {
			j++
		}
		out.Write(p[i:j])
		return j
	}

	out.Write(p[i : i+2])
	return i + 2
}

func parseNum(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
