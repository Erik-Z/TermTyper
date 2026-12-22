package steam

import (
	"testing"

	"termtyper/internal/ports"
)

// collect returns a notify callback that records events in order.
func collect() (func(ports.RaceEvent), func() []ports.RaceEvent) {
	var events []ports.RaceEvent
	notify := func(event ports.RaceEvent) { events = append(events, event) }
	return notify, func() []ports.RaceEvent { return events }
}

func TestLocalSessionWaitsInRoom(t *testing.T) {
	notify, events := collect()
	hub := NewLocalSession()
	session := hub.Join("Player", func() []rune { return []rune("hello") }, notify, nil)

	code := session.Matchmake()
	if code == "" {
		t.Fatal("Matchmake returned an empty room code")
	}
	got := events()
	if len(got) != 1 || got[0].Kind != ports.RaceWaiting || got[0].Room != code {
		t.Fatalf("expected one RaceWaiting for %q, got %+v", code, got)
	}

	// No opponent exists offline: these must be harmless no-ops.
	session.Progress(3, 50)
	session.Finish(50)
	session.Rematch()
	session.Leave()
	if extra := events(); len(extra) != 1 {
		t.Fatalf("offline session produced extra events: %+v", extra)
	}
}

func TestLocalSessionJoinRoom(t *testing.T) {
	notify, events := collect()
	session := NewLocalSession().Join("Player", nil, notify, nil)

	if _, err := session.JoinRoom("  "); err == nil {
		t.Fatal("expected an error for an empty room code")
	}
	code, err := session.JoinRoom(" abcd ")
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	if code != "ABCD" {
		t.Fatalf("room code = %q, want ABCD", code)
	}
	got := events()
	if len(got) != 1 || got[0].Kind != ports.RaceWaiting || got[0].Room != "ABCD" {
		t.Fatalf("expected RaceWaiting for ABCD, got %+v", got)
	}
}

func TestLocalSessionNilNotifyDoesNotPanic(t *testing.T) {
	session := NewLocalSession().Join("Player", nil, nil, nil)
	session.CreateRoom()
	session.Leave()
}
