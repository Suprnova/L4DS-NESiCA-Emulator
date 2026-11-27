package zet

import (
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/cardlock"
)

// SessionTTL is how long a reported session lasts without being reported again. Shims report
// every time they check the server (every 10 seconds) and whenever a session changes, so a
// session outlives it only when its shim has stopped or lost the server.
const SessionTTL = time.Minute

// ReportSessions makes sessions the play sessions of the shim shim; the shim's sessions not among
// them have ended.
func (s *Server) ReportSessions(shim string, sessions []cardlock.Session) error {
	players := make(map[string]int64, len(sessions))
	for _, session := range sessions {
		players[session.Holder] = session.PlayerID
	}
	return s.store.ReplaceSessions(shim, players, s.now())
}

// readHolder holds the session a card read claims until the shim of the game that read the card
// reports it, which replaces it.
const readHolder = "card read"

// claimSession starts a session for the player whose card a game reads, and reports false when the
// player is in session on another game already. The check and the start happen together, so two
// games reading the card at once cannot both pass. The reading game's shim ends that game's own
// session before the read reaches the server, so a game never refuses its own player.
func (s *Server) claimSession(playerID int64) (bool, error) {
	s.claiming.Lock()
	defer s.claiming.Unlock()
	inSession, err := s.inSession(playerID)
	if err != nil || inSession {
		return false, err
	}
	return true, s.store.StartSession(playerID, readHolder, readHolder, s.now())
}

// inSession reports whether the player is in session on a game. A session lasts SessionTTL from
// its last report, and every stored session lasts at least SessionTTL from the server's start, so
// that the games still in play while the server was down can be reported again before their
// sessions end. A session past both has ended, and is dropped.
func (s *Server) inSession(playerID int64) (bool, error) {
	renewed, found, err := s.store.SessionRenewed(playerID)
	if err != nil || !found {
		return false, err
	}
	now := s.now()
	if now.Sub(renewed) < SessionTTL || now.Sub(s.started) < SessionTTL {
		return true, nil
	}
	return false, s.store.EndSession(playerID)
}
