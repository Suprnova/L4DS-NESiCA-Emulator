package store

import (
	"database/sql"
	"errors"
	"time"
)

// ReplaceSessions makes players, by holder, the play sessions of the shim shim, renewed at at: the
// shim's sessions not among them end. A player in session under another shim moves to this one.
func (s *Store) ReplaceSessions(shim string, players map[string]int64, at time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM play_sessions WHERE shim = ?`, shim); err != nil {
		return err
	}
	for holder, playerID := range players {
		if _, err := tx.Exec(`INSERT OR REPLACE INTO play_sessions (player_id, shim, holder, renewed_at) VALUES (?, ?, ?, ?)`,
			playerID, shim, holder, at.Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// StartSession puts the player in a play session of shim and holder, renewed at at, in place of
// any session they had.
func (s *Store) StartSession(playerID int64, shim, holder string, at time.Time) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO play_sessions (player_id, shim, holder, renewed_at) VALUES (?, ?, ?, ?)`,
		playerID, shim, holder, at.Unix())
	return err
}

// SessionRenewed returns when the player's play session was last renewed, and false when the
// player has none.
func (s *Store) SessionRenewed(playerID int64) (time.Time, bool, error) {
	var renewed int64
	err := s.db.QueryRow(`SELECT renewed_at FROM play_sessions WHERE player_id = ?`, playerID).Scan(&renewed)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return time.Unix(renewed, 0), true, nil
}

// EndSession ends the player's play session, if they have one.
func (s *Store) EndSession(playerID int64) error {
	_, err := s.db.Exec(`DELETE FROM play_sessions WHERE player_id = ?`, playerID)
	return err
}
