package zet_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/cardlock"
	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/zet"
)

const lockedCard = "7020392000000001"

// newSessionServer returns a server with a player on lockedCard, started at start, on a clock the
// test moves.
func newSessionServer(t *testing.T, start time.Time) (*zet.Server, int64, *time.Time) {
	t.Helper()
	server, s := newServer(t)
	player, err := s.Register(lockedCard, "Mika", 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	now := start
	server.SetClock(func() time.Time { return now })
	server.SetStarted(start)
	return server, player.ID, &now
}

var sessionStart = time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC)

func TestServer_Select_PlayerInSessionElsewhere_IsInUse(t *testing.T) {
	server, player, now := newSessionServer(t, sessionStart)
	*now = now.Add(2 * zet.SessionTTL)
	server.ReportSessions("shim-a", []cardlock.Session{{Holder: "shim-a/1", PlayerID: player}})

	reply, err := server.Select(lockedCard)

	if err != nil || reply.Status != 1 || reply.Body != "123\n1\n"+lockedCard+"\n" {
		t.Fatalf("Select() = %+v, %v", reply, err)
	}
}

func TestServer_Select_SessionReportedEnded_IsFree(t *testing.T) {
	server, player, now := newSessionServer(t, sessionStart)
	*now = now.Add(2 * zet.SessionTTL)
	server.ReportSessions("shim-a", []cardlock.Session{{Holder: "shim-a/1", PlayerID: player}})
	server.ReportSessions("shim-a", nil)

	reply, err := server.Select(lockedCard)

	if err != nil || reply.Status != 1 || reply.Body[:2] != "1\n" {
		t.Fatalf("Select() = %+v, %v", reply, err)
	}
}

func TestServer_Select_SessionNotReportedAgain_EndsAfterTheTTL(t *testing.T) {
	server, player, now := newSessionServer(t, sessionStart)
	*now = now.Add(2 * zet.SessionTTL)
	server.ReportSessions("shim-a", []cardlock.Session{{Holder: "shim-a/1", PlayerID: player}})
	*now = now.Add(zet.SessionTTL)

	reply, err := server.Select(lockedCard)

	if err != nil || reply.Body[:2] != "1\n" {
		t.Fatalf("Select() = %+v, %v", reply, err)
	}
}

func TestServer_Select_SessionFromBeforeTheStart_LastsTheTTLFromTheStart(t *testing.T) {
	server, player, now := newSessionServer(t, sessionStart)
	server.ReportSessions("shim-a", []cardlock.Session{{Holder: "shim-a/1", PlayerID: player}})
	server.SetStarted(now.Add(time.Hour))
	*now = now.Add(time.Hour + zet.SessionTTL - time.Second)

	during, errDuring := server.Select(lockedCard)
	*now = now.Add(time.Second)
	after, errAfter := server.Select(lockedCard)

	if errDuring != nil || errAfter != nil || during.Body[:4] != "123\n" || after.Body[:2] != "1\n" {
		t.Fatalf("Select() during the grace = %+v, %v; after = %+v, %v", during, errDuring, after, errAfter)
	}
}

func TestServer_Select_SecondReadBeforeTheFirstGamesReport_IsInUse(t *testing.T) {
	server, _, now := newSessionServer(t, sessionStart)
	*now = now.Add(2 * zet.SessionTTL)
	first, errFirst := server.Select(lockedCard)

	second, errSecond := server.Select(lockedCard)

	if errFirst != nil || errSecond != nil || !strings.HasPrefix(first.Body, "1\n") || !strings.HasPrefix(second.Body, "123\n") {
		t.Fatalf("Select() = %+v, %v; again = %+v, %v", first, errFirst, second, errSecond)
	}
}

func TestServer_Select_AfterTheReadingGameEnded_IsFree(t *testing.T) {
	server, player, now := newSessionServer(t, sessionStart)
	*now = now.Add(2 * zet.SessionTTL)
	server.Select(lockedCard)
	server.ReportSessions("shim-a", []cardlock.Session{{Holder: "shim-a/1", PlayerID: player}})
	server.ReportSessions("shim-a", nil)

	reply, err := server.Select(lockedCard)

	if err != nil || !strings.HasPrefix(reply.Body, "1\n") {
		t.Fatalf("Select() = %+v, %v", reply, err)
	}
}
