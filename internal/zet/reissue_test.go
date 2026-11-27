package zet_test

import (
	"testing"
	"time"

	"github.com/Suprnova/L4DS-NESiCA-Emulator/internal/wire"
)

const (
	oldCard = "7020392000000001"
	newCard = "7020392000000002"
)

func TestServer_ReissueTest_ReservedCard_OffersTheReissueWithTheOldCard(t *testing.T) {
	server, s := newServer(t)
	s.Register(oldCard, "Mika", 2, 1)
	if err := s.ReserveReissue(oldCard, newCard, time.Now()); err != nil {
		t.Fatal(err)
	}

	reply, err := server.ReissueTest(newCard)

	if err != nil || reply.Status != 1 || reply.Body != "1\n1\n"+oldCard+"\n" {
		t.Fatalf("ReissueTest() = %+v, %v", reply, err)
	}
}

func TestServer_Reissue_MovesThePlayerAndSucceedsAgain(t *testing.T) {
	server, s := newServer(t)
	player, _ := s.Register(oldCard, "Mika", 2, 1)
	if err := s.ReserveReissue(oldCard, newCard, time.Now()); err != nil {
		t.Fatal(err)
	}

	first, errFirst := server.Reissue(newCard)
	second, errSecond := server.Reissue(newCard)

	moved, err := s.PlayerByCard(newCard)
	if errFirst != nil || errSecond != nil || first.Body != "1\n1\n" || second.Body != "1\n1\n" || err != nil || moved.ID != player.ID {
		t.Fatalf("Reissue() = %+v, %v; again %+v, %v; new card %+v, %v", first, errFirst, second, errSecond, moved, err)
	}
}

func TestServer_Reissue_NothingReserved_Fails(t *testing.T) {
	server, _ := newServer(t)

	reply, err := server.Reissue(newCard)

	if err != nil || reply.Status != wire.CardStatusNoReissue || reply.Body != "0\n1\n" {
		t.Fatalf("Reissue() = %+v, %v", reply, err)
	}
}
