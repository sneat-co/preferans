// Copyright 2026 Sneat.app

package facade4preferans

import (
	"testing"

	"github.com/sneat-games/preferans/server-go/preferans"
)

func TestConservativeAWOLNeverEscalatesContractOrWhistLiability(t *testing.T) {
	game := preferans.Game{
		Phase:    preferans.PhaseDeclaring,
		Current:  0,
		Declarer: 0,
		Auction: preferans.Auction{
			Highest:       preferans.GameContract(6, preferans.Spades),
			HighestBidder: 0,
		},
	}
	action, err := conservativeAWOLAction(game, 0)
	if err != nil {
		t.Fatal(err)
	}
	if action != (preferans.Action{
		Type:     preferans.ActionDeclare,
		Contract: preferans.GameContract(6, preferans.Spades),
	}) {
		t.Fatalf("declaration timeout escalated risk: %s", action.ID())
	}

	game = preferans.Game{
		Phase:    preferans.PhaseWhisting,
		Current:  1,
		Declarer: 0,
		Contract: preferans.GameContract(6, preferans.Spades),
	}
	action, err = conservativeAWOLAction(game, 1)
	if err != nil {
		t.Fatal(err)
	}
	if action.Type != preferans.ActionPass {
		t.Fatalf("whist timeout volunteered liability: %s", action.ID())
	}
}

func TestConservativeAWOLChoosesOpenDefenseAndProtectsCurrentSide(t *testing.T) {
	modeGame := preferans.Game{
		Phase:   preferans.PhaseWhistMode,
		Current: 1,
	}
	action, err := conservativeAWOLAction(modeGame, 1)
	if err != nil {
		t.Fatal(err)
	}
	if action.Type != preferans.ActionOpenWhist {
		t.Fatalf("mode timeout=%s, want open defense", action.ID())
	}

	game := preferans.Game{
		Phase:       preferans.PhasePlaying,
		Current:     1,
		CurrentHand: 2,
		Declarer:    0,
		Contract:    preferans.GameContract(6, preferans.Spades),
		Hands: [3][]preferans.Card{
			nil,
			nil,
			{
				{Suit: preferans.Clubs, Rank: preferans.Seven},
				{Suit: preferans.Clubs, Rank: preferans.Ace},
			},
		},
	}
	action, err = conservativeAWOLAction(game, 1)
	if err != nil {
		t.Fatal(err)
	}
	if action.Card.Rank != preferans.Ace {
		t.Fatalf("open-defense timeout selected %s, want highest legal defensive card", action.ID())
	}

	game.Current = 0
	game.CurrentHand = 0
	game.Hands[0] = []preferans.Card{
		{Suit: preferans.Hearts, Rank: preferans.Seven},
		{Suit: preferans.Hearts, Rank: preferans.Ace},
	}
	action, err = conservativeAWOLAction(game, 0)
	if err != nil {
		t.Fatal(err)
	}
	if action.Card.Rank != preferans.Ace {
		t.Fatalf("declarer timeout selected %s, want highest legal contract card", action.ID())
	}
}
