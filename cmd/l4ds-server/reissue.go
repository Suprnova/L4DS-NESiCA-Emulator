package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/store"
)

// reissue reserves moving the player of one card onto a new card, carried out when the new card
// is next read and the player answers yes, or cancels the player's pending reservation. The
// server may be running.
func reissue(args []string) error {
	flags := flag.NewFlagSet("l4ds-server reissue", flag.ContinueOnError)
	database := flags.String("db", "l4ds.db", "SQLite database holding the players; it must exist")
	card := flags.String("card", "", "16-digit number of the player's current card")
	to := flags.String("to", "", "16-digit number of the new card, which must have no player")
	cancel := flags.Bool("cancel", false, "cancel the player's pending reissue instead")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	switch {
	case flags.NArg() > 0:
		return fmt.Errorf("reissue: unexpected argument %q", flags.Arg(0))
	case *cancel == (*to != ""):
		return errors.New("reissue: give either -to or -cancel")
	}
	if _, err := os.Stat(*database); err != nil {
		return fmt.Errorf("reissue: no database at %s", *database)
	}

	s, err := store.Open(*database)
	if err != nil {
		return err
	}
	defer s.Close()
	player, err := s.PlayerByCard(*card)
	if errors.Is(err, store.ErrNotRegistered) {
		return fmt.Errorf("reissue: card %q is not registered", *card)
	}
	if err != nil {
		return err
	}

	if *cancel {
		cancelled, err := s.CancelReissue(*card)
		if err != nil {
			return err
		}
		if !cancelled {
			return fmt.Errorf("reissue: %s (player %d) has no pending reissue", player.Name, player.ID)
		}
		fmt.Printf("cancelled the pending reissue of %s (player %d)\n", player.Name, player.ID)
		return nil
	}

	err = s.ReserveReissue(*card, *to, time.Now())
	if errors.Is(err, store.ErrAlreadyRegistered) {
		return fmt.Errorf("reissue: card %q already has a player", *to)
	}
	if err != nil {
		return err
	}
	fmt.Printf("reserved a reissue of %s (player %d) onto card %s; read that card and answer yes to carry it out\n", player.Name, player.ID, *to)
	return nil
}
