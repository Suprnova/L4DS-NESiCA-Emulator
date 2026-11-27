package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrNoReissue reports that no reissue is reserved for a card.
var ErrNoReissue = errors.New("store: no reissue is reserved for this card")

// ReserveReissue reserves moving the player registered to oldCard onto newCard at newCard's next
// scan, replacing the player's pending reservation and any pending reservation of newCard. It
// returns ErrNotRegistered for an oldCard with no player, and ErrAlreadyRegistered for a newCard
// that has one.
func (s *Store) ReserveReissue(oldCard, newCard string, at time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var playerID int64
	err = tx.QueryRow(`SELECT player_id FROM cards WHERE card_id = ?`, oldCard).Scan(&playerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotRegistered
	}
	if err != nil {
		return err
	}
	var taken bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM cards WHERE card_id = ?)`, newCard).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return ErrAlreadyRegistered
	}

	if _, err := tx.Exec(`DELETE FROM reissues WHERE player_id = ? AND reissued_at IS NULL`, playerID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO reissues (new_card_id, old_card_id, player_id, reserved_at) VALUES (?, ?, ?, ?)`,
		newCard, oldCard, playerID, at.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// CancelReissue drops the pending reissue of the player registered to oldCard, and reports
// whether there was one.
func (s *Store) CancelReissue(oldCard string) (bool, error) {
	cancelled, err := s.db.Exec(`DELETE FROM reissues WHERE reissued_at IS NULL AND player_id = (SELECT player_id FROM cards WHERE card_id = ?)`, oldCard)
	if err != nil {
		return false, err
	}
	rows, err := cancelled.RowsAffected()
	return rows > 0, err
}

// PendingReissue returns the card whose player a pending reissue moves onto newCard, or
// ErrNoReissue.
func (s *Store) PendingReissue(newCard string) (oldCard string, err error) {
	err = s.db.QueryRow(`SELECT old_card_id FROM reissues WHERE new_card_id = ? AND reissued_at IS NULL`, newCard).Scan(&oldCard)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoReissue
	}
	return oldCard, err
}

// Reissue carries out the reissue reserved for newCard: the player's old card stops being
// theirs and newCard becomes it. Asked again for a reissue already carried out, it does nothing,
// as the game may ask twice. It returns ErrNoReissue when none is reserved, and
// ErrAlreadyRegistered when newCard was registered to a player since the reservation.
func (s *Store) Reissue(newCard string, at time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var oldCard string
	var playerID int64
	var reissuedAt sql.NullInt64
	err = tx.QueryRow(`SELECT old_card_id, player_id, reissued_at FROM reissues WHERE new_card_id = ?`, newCard).Scan(&oldCard, &playerID, &reissuedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoReissue
	}
	if err != nil || reissuedAt.Valid {
		return err
	}

	moved, err := tx.Exec(`INSERT OR IGNORE INTO cards (card_id, player_id) VALUES (?, ?)`, newCard, playerID)
	if err != nil {
		return err
	}
	if rows, _ := moved.RowsAffected(); rows == 0 {
		return ErrAlreadyRegistered
	}
	if _, err := tx.Exec(`DELETE FROM cards WHERE card_id = ? AND player_id = ?`, oldCard, playerID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE reissues SET reissued_at = ? WHERE new_card_id = ?`, at.Unix(), newCard); err != nil {
		return err
	}
	return tx.Commit()
}
