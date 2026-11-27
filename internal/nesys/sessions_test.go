package nesys_test

import (
	"net"
	"sync"
	"testing"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/cardlock"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/nesys"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/wire"
)

// sessionRecorder is a cardlock.Reporter that keeps the latest report.
type sessionRecorder struct {
	mu       sync.Mutex
	sessions []cardlock.Session
	reports  int
}

func (r *sessionRecorder) ReportSessions(shim string, sessions []cardlock.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions, r.reports = sessions, r.reports+1
	return nil
}

func (r *sessionRecorder) latest() ([]cardlock.Session, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sessions, r.reports
}

// serveFollowing serves the test config with a backend that accepts every request and a tracker
// reporting to the returned recorder, and returns the game's end of the pipe.
func serveFollowing(t *testing.T) (net.Conn, *sessionRecorder) {
	t.Helper()
	recorder := &sessionRecorder{}
	config := testConfig
	config.Backend = backend{Cards: fakeCards{}, post: func(string, []byte) (int, []byte, error) {
		return 200, []byte("1\n1\n0\n"), nil
	}}
	config.Sessions = cardlock.NewTracker(recorder)
	game, service := net.Pipe()
	t.Cleanup(func() { game.Close() })
	go nesys.Serve(service, config)
	return game, recorder
}

// post sends a tunnelled request and reads both its reply frames.
func post(t *testing.T, game net.Conn, url, body string) {
	t.Helper()
	exchange(t, game, wire.HTTPPost, httpPostPayload(url, body))
	if _, err := wire.ReadFrame(game); err != nil {
		t.Fatal(err)
	}
}

func cardSelectPayload() []byte {
	payload := make([]byte, 0x18)
	copy(payload, "7020392000000001")
	return payload
}

func TestServe_Login_BeginsTheSession(t *testing.T) {
	game, recorder := serveFollowing(t)

	post(t, game, "http://lobby/login", "player_id=4&tenpo_id=1")

	if sessions, _ := recorder.latest(); len(sessions) != 1 || sessions[0].PlayerID != 4 {
		t.Fatalf("sessions = %+v", sessions)
	}
}

func TestServe_GuestLogin_BeginsNoSession(t *testing.T) {
	game, recorder := serveFollowing(t)

	post(t, game, "http://lobby/login", "player_id=-1")

	if _, reports := recorder.latest(); reports != 0 {
		t.Fatalf("reports = %d, want 0", reports)
	}
}

func TestServe_Close_EndsTheSession(t *testing.T) {
	game, recorder := serveFollowing(t)
	post(t, game, "http://lobby/login", "player_id=4")

	post(t, game, "http://lobby/close", "player_id=4")

	if sessions, reports := recorder.latest(); reports != 2 || len(sessions) != 0 {
		t.Fatalf("report %d = %+v", reports, sessions)
	}
}

func TestServe_CardSelect_EndsTheSessionBeforeTheLookup(t *testing.T) {
	game, recorder := serveFollowing(t)
	post(t, game, "http://lobby/login", "player_id=4")

	exchange(t, game, wire.CardSelect, cardSelectPayload())

	if sessions, reports := recorder.latest(); reports != 2 || len(sessions) != 0 {
		t.Fatalf("report %d = %+v", reports, sessions)
	}
}

func TestServe_Disconnect_EndsTheSession(t *testing.T) {
	game, recorder := serveFollowing(t)
	post(t, game, "http://lobby/login", "player_id=4")

	game.Close()

	deadline := time.Now().Add(time.Second)
	for {
		sessions, reports := recorder.latest()
		if reports == 2 && len(sessions) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("report %d = %+v", reports, sessions)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// playerCards is a card server whose every card is player 4's.
type playerCards struct{ fakeCards }

func (playerCards) Select(cardID string) (wire.CardReply, error) {
	return wire.CardReply{Status: 1, Body: "1\n1\n" + cardID + "\n4\nMika\n"}, nil
}

func TestServe_CardSelectFindingAPlayer_BeginsTheSession(t *testing.T) {
	recorder := &sessionRecorder{}
	config := testConfig
	config.Backend = backend{Cards: playerCards{}}
	config.Sessions = cardlock.NewTracker(recorder)
	game, service := net.Pipe()
	t.Cleanup(func() { game.Close() })
	go nesys.Serve(service, config)

	exchange(t, game, wire.CardSelect, cardSelectPayload())

	if sessions, _ := recorder.latest(); len(sessions) != 1 || sessions[0].PlayerID != 4 {
		t.Fatalf("sessions = %+v", sessions)
	}
}
