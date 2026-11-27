package cardlock

import (
	"testing"
	"time"
)

// recorder is a Reporter that keeps the last report.
type recorder struct {
	reports  int
	shim     string
	sessions []Session
}

func (r *recorder) ReportSessions(shim string, sessions []Session) error {
	r.reports++
	r.shim, r.sessions = shim, sessions
	return nil
}

// newTestTracker returns a tracker reporting to a recorder, on a clock the test moves.
func newTestTracker() (*Tracker, *recorder, *time.Time) {
	r := &recorder{}
	now := time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC)
	t := NewTracker(r)
	t.now = func() time.Time { return now }
	return t, r, &now
}

func TestGame_Begin_ReportsTheSession(t *testing.T) {
	tracker, r, _ := newTestTracker()
	game := tracker.Open()

	game.Begin(4)

	if r.reports != 1 || r.shim != tracker.shim || len(r.sessions) != 1 || r.sessions[0].PlayerID != 4 || r.sessions[0].Holder != game.holder {
		t.Fatalf("report %d = %q, %+v", r.reports, r.shim, r.sessions)
	}
}

func TestGame_End_ReportsNoSession(t *testing.T) {
	tracker, r, _ := newTestTracker()
	game := tracker.Open()
	game.Begin(4)

	game.End()

	if r.reports != 2 || len(r.sessions) != 0 {
		t.Fatalf("report %d = %+v", r.reports, r.sessions)
	}
}

func TestGame_Seen_ReportsNothingNew(t *testing.T) {
	tracker, r, _ := newTestTracker()
	game := tracker.Open()
	game.Begin(4)

	game.Seen()

	if r.reports != 1 {
		t.Fatalf("reports = %d, want 1", r.reports)
	}
}

func TestTracker_Report_ListsEachGameInPlay(t *testing.T) {
	tracker, r, _ := newTestTracker()
	first, second, _ := tracker.Open(), tracker.Open(), tracker.Open()
	first.Begin(4)
	second.Begin(5)

	err := tracker.Report()

	if err != nil || len(r.sessions) != 2 || first.holder == second.holder {
		t.Fatalf("Report() = %v; sessions %+v", err, r.sessions)
	}
}

func TestTracker_Report_DropsASessionIdleTooLong(t *testing.T) {
	tracker, r, now := newTestTracker()
	game := tracker.Open()
	game.Begin(4)
	*now = now.Add(Idle)

	err := tracker.Report()

	if err != nil || len(r.sessions) != 0 {
		t.Fatalf("Report() = %v; sessions %+v", err, r.sessions)
	}
}

func TestTracker_Report_KeepsASessionSeenRecently(t *testing.T) {
	tracker, r, now := newTestTracker()
	game := tracker.Open()
	game.Begin(4)
	*now = now.Add(Idle - time.Minute)
	game.Seen()
	*now = now.Add(Idle - time.Minute)

	err := tracker.Report()

	if err != nil || len(r.sessions) != 1 {
		t.Fatalf("Report() = %v; sessions %+v", err, r.sessions)
	}
}

func TestGame_Close_EndsTheSessionAndStopsTracking(t *testing.T) {
	tracker, r, _ := newTestTracker()
	game := tracker.Open()
	game.Begin(4)

	game.Close()

	if len(r.sessions) != 0 || len(tracker.games) != 0 {
		t.Fatalf("sessions %+v, games %d", r.sessions, len(tracker.games))
	}
}

func TestNilTracker_DoesNothing(t *testing.T) {
	var tracker *Tracker

	game := tracker.Open()
	game.Begin(4)
	game.Close()

	if game != nil || tracker.Report() != nil {
		t.Fatal("a nil tracker tracked a game")
	}
}

func TestGame_Read_ReportsTheSession(t *testing.T) {
	tracker, r, _ := newTestTracker()
	game := tracker.Open()

	game.Read(4)

	if r.reports != 1 || len(r.sessions) != 1 || r.sessions[0].PlayerID != 4 {
		t.Fatalf("report %d = %+v", r.reports, r.sessions)
	}
}

func TestGame_BeginAfterRead_ReportsNothingNew(t *testing.T) {
	tracker, r, _ := newTestTracker()
	game := tracker.Open()
	game.Read(4)

	game.Begin(4)

	if r.reports != 1 {
		t.Fatalf("reports = %d, want 1", r.reports)
	}
}

func TestTracker_Report_DropsAReadNeverLoggedInAfterReadIdle(t *testing.T) {
	tracker, r, now := newTestTracker()
	game := tracker.Open()
	game.Read(4)
	*now = now.Add(ReadIdle)

	err := tracker.Report()

	if err != nil || len(r.sessions) != 0 {
		t.Fatalf("Report() = %v; sessions %+v", err, r.sessions)
	}
}

func TestTracker_Report_KeepsALoginPastReadIdle(t *testing.T) {
	tracker, r, now := newTestTracker()
	game := tracker.Open()
	game.Read(4)
	game.Begin(4)
	*now = now.Add(ReadIdle)

	err := tracker.Report()

	if err != nil || len(r.sessions) != 1 {
		t.Fatalf("Report() = %v; sessions %+v", err, r.sessions)
	}
}
