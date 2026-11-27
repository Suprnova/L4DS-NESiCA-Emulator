package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/store"
)

const newCard = "7020392000000200"

var reservedAt = time.Date(2027, 4, 1, 12, 0, 0, 0, time.UTC)

func TestReserveReissue_PendsUntilCarriedOut(t *testing.T) {
	s := openStore(t)
	register(t, s)

	err := s.ReserveReissue(card, newCard, reservedAt)

	if old, errPending := s.PendingReissue(newCard); err != nil || errPending != nil || old != card {
		t.Fatalf("ReserveReissue() = %v; PendingReissue() = %q, %v", err, old, errPending)
	}
}

func TestReserveReissue_UnknownOldCard_ReturnsErrNotRegistered(t *testing.T) {
	s := openStore(t)

	err := s.ReserveReissue(card, newCard, reservedAt)

	if !errors.Is(err, store.ErrNotRegistered) {
		t.Fatalf("ReserveReissue() = %v, want ErrNotRegistered", err)
	}
}

func TestReserveReissue_RegisteredNewCard_ReturnsErrAlreadyRegistered(t *testing.T) {
	s := openStore(t)
	register(t, s)
	if _, err := s.Register(newCard, "Ren", 1, 1); err != nil {
		t.Fatal(err)
	}

	err := s.ReserveReissue(card, newCard, reservedAt)

	if !errors.Is(err, store.ErrAlreadyRegistered) {
		t.Fatalf("ReserveReissue() = %v, want ErrAlreadyRegistered", err)
	}
}

func TestReserveReissue_Again_ReplacesThePlayersReservation(t *testing.T) {
	s := openStore(t)
	register(t, s)
	if err := s.ReserveReissue(card, "7020392000000300", reservedAt); err != nil {
		t.Fatal(err)
	}

	err := s.ReserveReissue(card, newCard, reservedAt)

	_, errFirst := s.PendingReissue("7020392000000300")
	if _, errSecond := s.PendingReissue(newCard); err != nil || !errors.Is(errFirst, store.ErrNoReissue) || errSecond != nil {
		t.Fatalf("ReserveReissue() = %v; first %v, second %v", err, errFirst, errSecond)
	}
}

func TestCancelReissue_DropsThePendingReservation(t *testing.T) {
	s := openStore(t)
	register(t, s)
	if err := s.ReserveReissue(card, newCard, reservedAt); err != nil {
		t.Fatal(err)
	}

	cancelled, err := s.CancelReissue(card)

	if _, errPending := s.PendingReissue(newCard); err != nil || !cancelled || !errors.Is(errPending, store.ErrNoReissue) {
		t.Fatalf("CancelReissue() = %v, %v; PendingReissue() error = %v", cancelled, err, errPending)
	}
}

func TestReissue_MovesThePlayerToTheNewCard(t *testing.T) {
	s := openStore(t)
	player := register(t, s)
	if err := s.ReserveReissue(card, newCard, reservedAt); err != nil {
		t.Fatal(err)
	}

	err := s.Reissue(newCard, reservedAt.Add(time.Hour))

	moved, errNew := s.PlayerByCard(newCard)
	_, errOld := s.PlayerByCard(card)
	_, errPending := s.PendingReissue(newCard)
	if err != nil || errNew != nil || moved.ID != player.ID || !errors.Is(errOld, store.ErrNotRegistered) || !errors.Is(errPending, store.ErrNoReissue) {
		t.Fatalf("Reissue() = %v; new card %+v, %v; old card %v; pending %v", err, moved, errNew, errOld, errPending)
	}
}

func TestReissue_Again_Succeeds(t *testing.T) {
	s := openStore(t)
	register(t, s)
	if err := s.ReserveReissue(card, newCard, reservedAt); err != nil {
		t.Fatal(err)
	}
	if err := s.Reissue(newCard, reservedAt); err != nil {
		t.Fatal(err)
	}

	err := s.Reissue(newCard, reservedAt)

	if err != nil {
		t.Fatalf("Reissue() again = %v", err)
	}
}

func TestReissue_NothingReserved_ReturnsErrNoReissue(t *testing.T) {
	s := openStore(t)

	err := s.Reissue(newCard, reservedAt)

	if !errors.Is(err, store.ErrNoReissue) {
		t.Fatalf("Reissue() = %v, want ErrNoReissue", err)
	}
}

func TestReissue_NewCardRegisteredSinceTheReservation_ReturnsErrAlreadyRegistered(t *testing.T) {
	s := openStore(t)
	register(t, s)
	if err := s.ReserveReissue(card, newCard, reservedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Register(newCard, "Ren", 1, 1); err != nil {
		t.Fatal(err)
	}

	err := s.Reissue(newCard, reservedAt)

	if _, errOld := s.PlayerByCard(card); !errors.Is(err, store.ErrAlreadyRegistered) || errOld != nil {
		t.Fatalf("Reissue() = %v; old card %v", err, errOld)
	}
}
