package steam

// Wire format shared by the Steam race packets and the room codes.
//
// This file has no build tag and no Steamworks dependency: the encoding is
// plain Go so it can be unit tested without the Steam client or the DLL.

import (
	"encoding/base32"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"time"
)

// Packet kinds on the wire between two Steam peers.
const (
	packetStart    byte = 1
	packetProgress byte = 2
	packetFinish   byte = 3
	packetRematch  byte = 4
	packetLeave    byte = 5
)

// Room codes are the lobby SteamID in Crockford base32 (13 characters). That
// lets JoinRoom go straight to JoinLobby without a lobby-list round trip.
var roomCodeEncoding = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// ErrInvalidRoomCode is returned by JoinRoom for a code that is not a lobby ID.
var ErrInvalidRoomCode = errors.New("steam: invalid room code")

// lobbyCode renders a lobby SteamID as a shareable room code.
func lobbyCode(lobby uint64) string {
	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], lobby)
	return roomCodeEncoding.EncodeToString(raw[:])
}

// parseLobbyCode accepts a room code in any case, with or without the dashes
// and spaces players add when reading codes out loud.
func parseLobbyCode(code string) (uint64, error) {
	normalized := strings.ToUpper(strings.TrimSpace(code))
	normalized = strings.NewReplacer("-", "", " ", "").Replace(normalized)
	raw, err := roomCodeEncoding.DecodeString(normalized)
	if err != nil || len(raw) != 8 {
		return 0, ErrInvalidRoomCode
	}
	return binary.BigEndian.Uint64(raw), nil
}

// encodeStart carries the shared target and the agreed start time.
func encodeStart(target []rune, startAt time.Time) []byte {
	text := []byte(string(target))
	payload := make([]byte, 1+2+len(text)+8)
	payload[0] = packetStart
	binary.LittleEndian.PutUint16(payload[1:], uint16(len(text)))
	copy(payload[3:], text)
	binary.LittleEndian.PutUint64(payload[3+len(text):], uint64(startAt.UnixNano()))
	return payload
}

func decodeStart(payload []byte) ([]rune, time.Time, bool) {
	if len(payload) < 3 {
		return nil, time.Time{}, false
	}
	size := int(binary.LittleEndian.Uint16(payload[1:]))
	if len(payload) < 3+size+8 {
		return nil, time.Time{}, false
	}
	target := []rune(string(payload[3 : 3+size]))
	startAt := time.Unix(0, int64(binary.LittleEndian.Uint64(payload[3+size:])))
	return target, startAt, true
}

func encodeProgress(typed int, wpm float64) []byte {
	payload := make([]byte, 1+4+8)
	payload[0] = packetProgress
	binary.LittleEndian.PutUint32(payload[1:], uint32(max(typed, 0)))
	binary.LittleEndian.PutUint64(payload[5:], math.Float64bits(wpm))
	return payload
}

func decodeProgress(payload []byte) (int, float64, bool) {
	if len(payload) < 13 {
		return 0, 0, false
	}
	return int(binary.LittleEndian.Uint32(payload[1:])), math.Float64frombits(binary.LittleEndian.Uint64(payload[5:])), true
}

func encodeFinish(wpm float64) []byte {
	payload := make([]byte, 1+8)
	payload[0] = packetFinish
	binary.LittleEndian.PutUint64(payload[1:], math.Float64bits(wpm))
	return payload
}

func decodeFinish(payload []byte) (float64, bool) {
	if len(payload) < 9 {
		return 0, false
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(payload[1:])), true
}
