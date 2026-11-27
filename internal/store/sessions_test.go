package store_test

import (
	"testing"
	"time"
)

var sessionAt = time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC)

func TestReplaceSessions_RecordsTheShimsSessions(t *testing.T) {
	s := openStore(t)
	player := register(t, s)

	err := s.ReplaceSessions("shim-a", map[string]int64{"shim-a/1": player.ID}, sessionAt)

	renewed, found, errRenewed := s.SessionRenewed(player.ID)
	if err != nil || errRenewed != nil || !found || !renewed.Equal(sessionAt) {
		t.Fatalf("ReplaceSessions() = %v; SessionRenewed() = %v, %v, %v", err, renewed, found, errRenewed)
	}
}

func TestReplaceSessions_EndsTheShimsSessionsLeftOut(t *testing.T) {
	s := openStore(t)
	player := register(t, s)
	if err := s.ReplaceSessions("shim-a", map[string]int64{"shim-a/1": player.ID}, sessionAt); err != nil {
		t.Fatal(err)
	}

	err := s.ReplaceSessions("shim-a", nil, sessionAt)

	if _, found, errRenewed := s.SessionRenewed(player.ID); err != nil || errRenewed != nil || found {
		t.Fatalf("ReplaceSessions() = %v; session found = %v, %v", err, found, errRenewed)
	}
}

func TestReplaceSessions_LeavesOtherShimsSessions(t *testing.T) {
	s := openStore(t)
	player := register(t, s)
	if err := s.ReplaceSessions("shim-a", map[string]int64{"shim-a/1": player.ID}, sessionAt); err != nil {
		t.Fatal(err)
	}

	err := s.ReplaceSessions("shim-b", nil, sessionAt)

	if _, found, errRenewed := s.SessionRenewed(player.ID); err != nil || errRenewed != nil || !found {
		t.Fatalf("ReplaceSessions() = %v; session found = %v, %v", err, found, errRenewed)
	}
}

func TestEndSession_EndsThePlayersSession(t *testing.T) {
	s := openStore(t)
	player := register(t, s)
	if err := s.ReplaceSessions("shim-a", map[string]int64{"shim-a/1": player.ID}, sessionAt); err != nil {
		t.Fatal(err)
	}

	err := s.EndSession(player.ID)

	if _, found, errRenewed := s.SessionRenewed(player.ID); err != nil || errRenewed != nil || found {
		t.Fatalf("EndSession() = %v; session found = %v, %v", err, found, errRenewed)
	}
}

func TestStartSession_ReplacesThePlayersSession(t *testing.T) {
	s := openStore(t)
	player := register(t, s)
	if err := s.ReplaceSessions("shim-a", map[string]int64{"shim-a/1": player.ID}, sessionAt); err != nil {
		t.Fatal(err)
	}

	err := s.StartSession(player.ID, "login", "login", sessionAt.Add(time.Minute))

	renewed, found, errRenewed := s.SessionRenewed(player.ID)
	if err != nil || errRenewed != nil || !found || !renewed.Equal(sessionAt.Add(time.Minute)) {
		t.Fatalf("StartSession() = %v; SessionRenewed() = %v, %v, %v", err, renewed, found, errRenewed)
	}
}
