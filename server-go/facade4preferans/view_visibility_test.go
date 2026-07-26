// Copyright 2026 Sneat.app

package facade4preferans

import (
	"slices"
	"strings"
	"testing"

	"github.com/sneat-games/preferans/server-go/preferans"
)

func TestOpenWhistViewExposesDefendersButNeverDeclarerToDefense(t *testing.T) {
	record := openDefenseRecord()

	declarerView, err := viewFor(record, "declarer")
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleSeats(t, declarerView, 0, 1, 2)

	whisterView, err := viewFor(record, "whister")
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleSeats(t, whisterView, 1, 2)
	if whisterView.Turn != "Whister" || whisterView.TurnHand != "Passer" {
		t.Fatalf("turn actor=%q hand=%q", whisterView.Turn, whisterView.TurnHand)
	}
	passerHand := visibleHandAt(t, whisterView, 2)
	if !passerHand.IsOpen || !passerHand.Controlled {
		t.Fatalf("passer hand flags=%+v", passerHand)
	}
	wantAction := preferans.Action{
		Type: preferans.ActionPlay,
		Card: record.Engine.Hands[2][0],
	}.ID()
	if !slices.ContainsFunc(whisterView.LegalActions, func(action ActionView) bool {
		return action.ID == wantAction
	}) {
		t.Fatalf("whister legal actions=%+v, want passer action %s",
			whisterView.LegalActions, wantAction)
	}

	passerView, err := viewFor(record, "passer")
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleSeats(t, passerView, 1, 2)
	if len(passerView.LegalActions) != 0 {
		t.Fatalf("passer must not act while whister controls their hand: %+v", passerView.LegalActions)
	}
}

func TestClosedWhistViewKeepsEveryOtherHandSecret(t *testing.T) {
	record := openDefenseRecord()
	record.Engine.WhistMode = preferans.WhistModeClosed
	record.Engine.OpenHands = [3]bool{}
	record.Engine.DefenseController = -1
	record.Engine.Current = 2
	record.Engine.CurrentHand = 2

	for _, userID := range []string{"declarer", "whister", "passer"} {
		view, err := viewFor(record, userID)
		if err != nil {
			t.Fatal(err)
		}
		seat := playerSeat(record.Players, userID)
		assertVisibleSeats(t, view, seat)
	}
}

func TestOpenWhistAIPromptContainsOnlyLegallyVisibleHands(t *testing.T) {
	record := openDefenseRecord()
	record.Players[1].Kind = PlayerAI
	prompt := aiPrompt(record, 1, nil)

	if !strings.Contains(prompt, "You are acting for Passer") {
		t.Fatalf("prompt does not explain controlled hand:\n%s", prompt)
	}
	for _, card := range append(record.Engine.Hands[1], record.Engine.Hands[2]...) {
		if !strings.Contains(prompt, card.Emoji()) {
			t.Fatalf("prompt omits visible defender card %s:\n%s", card.Code(), prompt)
		}
	}
	for _, card := range record.Engine.Hands[0] {
		if strings.Contains(prompt, card.Emoji()) {
			t.Fatalf("prompt leaked declarer card %s:\n%s", card.Code(), prompt)
		}
	}
}

func TestMisereViewOpensBothDefenderHandsOnly(t *testing.T) {
	record := openDefenseRecord()
	record.Engine.Contract = preferans.Misere
	record.Engine.DefenseController = -1
	record.Engine.Current = 1
	record.Engine.CurrentHand = 1

	declarerView, err := viewFor(record, "declarer")
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleSeats(t, declarerView, 0, 1, 2)

	defenderView, err := viewFor(record, "whister")
	if err != nil {
		t.Fatal(err)
	}
	assertVisibleSeats(t, defenderView, 1, 2)
}

func openDefenseRecord() GameRecord {
	return GameRecord{
		ID:            "visible",
		HostUserID:    "declarer",
		Started:       true,
		PointsPerCoin: 10,
		StakeCoins:    50,
		Players: []Player{
			{UserID: "declarer", Name: "Declarer", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "whister", Name: "Whister", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "passer", Name: "Passer", Kind: PlayerHuman, MaxStakeCoins: 50},
		},
		Engine: preferans.Game{
			Phase:             preferans.PhasePlaying,
			Deal:              1,
			PoolTarget:        10,
			Current:           1,
			CurrentHand:       2,
			Declarer:          0,
			Contract:          preferans.GameContract(6, preferans.Spades),
			WhistMode:         preferans.WhistModeOpen,
			DefenseController: 1,
			OpenHands:         [3]bool{false, true, true},
			Hands: [3][]preferans.Card{
				{{Suit: preferans.Hearts, Rank: preferans.Ace}},
				{{Suit: preferans.Clubs, Rank: preferans.King}},
				{{Suit: preferans.Diamonds, Rank: preferans.Seven}},
			},
		},
	}
}

func assertVisibleSeats(t *testing.T, view View, want ...int) {
	t.Helper()
	got := make([]int, len(view.VisibleHands))
	for i, hand := range view.VisibleHands {
		got[i] = hand.Seat
	}
	if !slices.Equal(got, want) {
		t.Fatalf("visible seats=%v, want %v", got, want)
	}
}

func visibleHandAt(t *testing.T, view View, seat int) VisibleHandView {
	t.Helper()
	for _, hand := range view.VisibleHands {
		if hand.Seat == seat {
			return hand
		}
	}
	t.Fatalf("seat %d is not visible in %+v", seat, view.VisibleHands)
	return VisibleHandView{}
}
