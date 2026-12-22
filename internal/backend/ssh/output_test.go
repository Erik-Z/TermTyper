package sshbackend

import (
	"bytes"
	"testing"
)

func TestColumnPreservingWriterRestoresColumnAfterBareNewline(t *testing.T) {
	var out bytes.Buffer
	w := newColumnPreservingWriter(&out)

	w.Write([]byte("\x1b[5;10Habc")) // column 9, then 3 runes -> 12
	w.Write([]byte("\n"))
	w.Write([]byte("d"))

	want := "\x1b[5;10Habc\n\x1b[12Cd"
	if got := out.String(); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestColumnPreservingWriterLeavesExplicitCRLFAlone(t *testing.T) {
	var out bytes.Buffer
	w := newColumnPreservingWriter(&out)

	w.Write([]byte("ab\r\ncd"))

	if got, want := out.String(), "ab\r\ncd"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestColumnPreservingWriterTracksRelativeMoves(t *testing.T) {
	var out bytes.Buffer
	w := newColumnPreservingWriter(&out)

	w.Write([]byte("abcdef\x1b[4D\n"))

	want := "abcdef\x1b[4D\n\x1b[2C"
	if got := out.String(); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}
