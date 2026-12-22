package steam

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestLobbyCodeRoundTrip(t *testing.T) {
	lobbies := []uint64{1, 480, 109775240912345678, math.MaxUint64}
	for _, lobby := range lobbies {
		code := lobbyCode(lobby)
		if len(code) != 13 {
			t.Fatalf("lobbyCode(%d) = %q, want 13 characters", lobby, code)
		}
		got, err := parseLobbyCode(code)
		if err != nil {
			t.Fatalf("parseLobbyCode(%q): %v", code, err)
		}
		if got != lobby {
			t.Fatalf("round trip of %d = %d", lobby, got)
		}
	}
}

func TestLobbyCodeKnownValue(t *testing.T) {
	if code := lobbyCode(1); code != "0000000000002" {
		t.Fatalf("lobbyCode(1) = %q, want 0000000000002", code)
	}
}

func TestParseLobbyCodeNormalizes(t *testing.T) {
	want, err := parseLobbyCode(lobbyCode(480))
	if err != nil {
		t.Fatal(err)
	}
	code := lobbyCode(480)
	variants := []string{
		" " + code + " ",
		code[:4] + "-" + code[4:],
		strings.ToLower(code),
	}
	for _, variant := range variants {
		got, err := parseLobbyCode(variant)
		if err != nil || got != want {
			t.Fatalf("parseLobbyCode(%q) = %d, %v; want %d", variant, got, err, want)
		}
	}
}

func TestParseLobbyCodeRejects(t *testing.T) {
	for _, code := range []string{"", "   ", "ABC", "!!!!!!!!!!!!!", "0000000000000000"} {
		if _, err := parseLobbyCode(code); err == nil {
			t.Fatalf("parseLobbyCode(%q) succeeded, want error", code)
		}
	}
}

func TestStartPacketRoundTrip(t *testing.T) {
	target := []rune("héllo 世界")
	startAt := time.Unix(1234, 567890)
	gotTarget, gotStart, ok := decodeStart(encodeStart(target, startAt))
	if !ok {
		t.Fatal("decodeStart failed")
	}
	if string(gotTarget) != string(target) {
		t.Fatalf("target = %q, want %q", string(gotTarget), string(target))
	}
	if !gotStart.Equal(startAt) {
		t.Fatalf("startAt = %v, want %v", gotStart, startAt)
	}
}

func TestProgressPacketRoundTrip(t *testing.T) {
	typed, wpm, ok := decodeProgress(encodeProgress(42, 63.5))
	if !ok || typed != 42 || wpm != 63.5 {
		t.Fatalf("decodeProgress = %d, %v, %v", typed, wpm, ok)
	}
	if typed, _, _ := decodeProgress(encodeProgress(-3, 0)); typed != 0 {
		t.Fatalf("negative progress = %d, want 0", typed)
	}
}

func TestFinishPacketRoundTrip(t *testing.T) {
	wpm, ok := decodeFinish(encodeFinish(88.25))
	if !ok || wpm != 88.25 {
		t.Fatalf("decodeFinish = %v, %v", wpm, ok)
	}
}

func TestDecodeRejectsShortPackets(t *testing.T) {
	if _, _, ok := decodeStart([]byte{packetStart, 5, 0}); ok {
		t.Fatal("decodeStart accepted a truncated packet")
	}
	if _, _, ok := decodeProgress([]byte{packetProgress}); ok {
		t.Fatal("decodeProgress accepted a truncated packet")
	}
	if _, ok := decodeFinish(nil); ok {
		t.Fatal("decodeFinish accepted an empty packet")
	}
}
