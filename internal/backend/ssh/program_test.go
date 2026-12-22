package sshbackend

import (
	"testing"

	"charm.land/ssh"
)

func TestWindowSize(t *testing.T) {
	tests := []struct {
		name      string
		win       ssh.Window
		wantWidth int
		wantHght  int
	}{
		{"zero falls back to the default", ssh.Window{}, 80, 24},
		{"partial keeps the default for the missing side", ssh.Window{Width: 120}, 120, 24},
		{"client size wins", ssh.Window{Width: 120, Height: 40}, 120, 40},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			width, height := WindowSize(tt.win)
			if width != tt.wantWidth || height != tt.wantHght {
				t.Errorf("WindowSize(%+v) = (%d, %d), want (%d, %d)", tt.win, width, height, tt.wantWidth, tt.wantHght)
			}
		})
	}
}
