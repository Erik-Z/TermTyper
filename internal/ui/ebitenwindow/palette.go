package ebitenwindow

import "image/color"

// ansi16 is the classic xterm palette for the 16 basic colors.
var ansi16 = [16]color.RGBA{
	{0x00, 0x00, 0x00, 0xff}, // black
	{0xcd, 0x00, 0x00, 0xff}, // red
	{0x00, 0xcd, 0x00, 0xff}, // green
	{0xcd, 0xcd, 0x00, 0xff}, // yellow
	{0x00, 0x00, 0xee, 0xff}, // blue
	{0xcd, 0x00, 0xcd, 0xff}, // magenta
	{0x00, 0xcd, 0xcd, 0xff}, // cyan
	{0xe5, 0xe5, 0xe5, 0xff}, // white
	{0x7f, 0x7f, 0x7f, 0xff}, // bright black
	{0xff, 0x00, 0x00, 0xff}, // bright red
	{0x00, 0xff, 0x00, 0xff}, // bright green
	{0xff, 0xff, 0x00, 0xff}, // bright yellow
	{0x5c, 0x5c, 0xff, 0xff}, // bright blue
	{0xff, 0x00, 0xff, 0xff}, // bright magenta
	{0x00, 0xff, 0xff, 0xff}, // bright cyan
	{0xff, 0xff, 0xff, 0xff}, // bright white
}

// ansi256 resolves an xterm 256-color index.
func ansi256(n uint32) color.RGBA {
	if n < 16 {
		return ansi16[n]
	}
	if n < 232 {
		n -= 16
		levels := [6]uint8{0, 95, 135, 175, 215, 255}
		return color.RGBA{
			levels[(n/36)%6],
			levels[(n/6)%6],
			levels[n%6],
			0xff,
		}
	}
	g := uint8(8 + 10*(n-232))
	return color.RGBA{g, g, g, 0xff}
}

// resolveColor turns a parsed SGR color into a drawable one, using fallback
// for the terminal default.
func resolveColor(c Color, fallback color.RGBA) color.RGBA {
	switch c.Kind {
	case ColorANSI:
		return ansi16[c.Value&15]
	case ColorANSI256:
		return ansi256(c.Value & 255)
	case ColorRGB:
		return color.RGBA{
			uint8(c.Value >> 16),
			uint8(c.Value >> 8),
			uint8(c.Value),
			0xff,
		}
	default:
		return fallback
	}
}
