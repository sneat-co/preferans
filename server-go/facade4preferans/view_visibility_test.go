// Copyright 2026 Sneat.app

package facade4preferans

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-co/preferans/server-go/preferans"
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

func TestAIPromptIncludesPublicDecisionHistoryWithoutHiddenCards(t *testing.T) {
	record := openDefenseRecord()
	record.Players[1].Kind = PlayerAI
	record.Engine.Auction.History = []preferans.AuctionCall{
		{
			Seat: 0,
			Action: preferans.Action{
				Type:     preferans.ActionBid,
				Contract: preferans.GameContract(6, preferans.Spades),
			},
		},
		{Seat: 1, Action: preferans.Action{Type: preferans.ActionPass}},
	}
	record.Engine.LastTrick = []preferans.PlayedCard{
		{Seat: 0, Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.Seven}},
		{Seat: 1, Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.Eight}},
		{Seat: 2, Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.Nine}},
	}
	record.Engine.CurrentTrick = []preferans.PlayedCard{
		{Seat: 2, Card: preferans.Card{Suit: preferans.Hearts, Rank: preferans.Ten}},
	}
	for deal := 1; deal <= maxAIPromptDealHistory+2; deal++ {
		record.Engine.DealHistory = append(record.Engine.DealHistory, preferans.DealSummary{
			Deal:     deal,
			Contract: preferans.GameContract(6, preferans.Spades),
			Declarer: 0,
			Tricks:   [3]int{6, 2, 2},
			Reason:   preferans.DealEndAllTricksPlayed,
		})
	}
	hiddenDiscard := preferans.Card{Suit: preferans.Spades, Rank: preferans.Queen}
	record.Engine.Discard = []preferans.Card{hiddenDiscard}
	record.Engine.Scores[0].Whists[1] = 12
	record.Engine.Scores[0].Whists[2] = 34

	prompt := aiPrompt(record, 1, nil)
	contract := preferans.GameContract(6, preferans.Spades).Label()
	for _, want := range []string{
		fmt.Sprintf("Auction history (oldest to newest): Declarer=%s; Whister=Pass;", contract),
		fmt.Sprintf(
			"Last completed trick: Declarer=%s Whister=%s Passer=%s.",
			record.Engine.LastTrick[0].Card.Emoji(),
			record.Engine.LastTrick[1].Card.Emoji(),
			record.Engine.LastTrick[2].Card.Emoji(),
		),
		fmt.Sprintf("Current trick: Passer=%s.", record.Engine.CurrentTrick[0].Card.Emoji()),
		fmt.Sprintf(
			"Deal 3: contract=%s; declarer=Declarer; tricks=Declarer:6,Whister:2,Passer:2; reason=all_tricks_played",
			contract,
		),
		fmt.Sprintf(
			"Deal 7: contract=%s; declarer=Declarer; tricks=Declarer:6,Whister:2,Passer:2; reason=all_tricks_played",
			contract,
		),
		"Declarer(pool=0,mountain=0,tricks=0,whists_vs=Whister:12|Passer:34);",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt does not contain %q:\n%s", want, prompt)
		}
	}
	for _, absent := range []string{
		"Deal 1: contract=",
		"Deal 2: contract=",
		record.Engine.Hands[0][0].Emoji(),
		hiddenDiscard.Emoji(),
	} {
		if strings.Contains(prompt, absent) {
			t.Fatalf("prompt leaked or exceeded its history bound with %q:\n%s", absent, prompt)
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

func TestForehandMisereViewKeepsDefenseClosedUntilLead(t *testing.T) {
	record := openDefenseRecord()
	record.Engine.Contract = preferans.Misere
	record.Engine.Forehand = 0
	record.Engine.Declarer = 0
	record.Engine.Current = 0
	record.Engine.CurrentHand = 0
	record.Engine.DefenseController = -1
	record.Engine.OpenHands = [3]bool{}
	record.Engine.MisereDefensePending = true

	for seat, player := range record.Players {
		view, err := viewFor(record, player.UserID)
		if err != nil {
			t.Fatal(err)
		}
		assertVisibleSeats(t, view, seat)
	}
	if err := record.Engine.Apply(0, preferans.Action{
		Type: preferans.ActionPlay,
		Card: record.Engine.Hands[0][0],
	}); err != nil {
		t.Fatal(err)
	}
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
