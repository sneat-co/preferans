// Copyright 2026 Sneat.app

package preferans

import (
	"errors"
	"slices"
	"testing"
)

func TestContractAuctionOrder(t *testing.T) {
	cases := []struct {
		contract Contract
		rank     int
	}{
		{GameContract(6, Spades), 0},
		{GameContract(8, NoTrump), 14},
		{Misere, 15},
		{GameContract(9, Spades), 16},
		{GameContract(10, NoTrump), 25},
	}
	for _, tc := range cases {
		if got := tc.contract.Rank(); got != tc.rank {
			t.Errorf("%s rank = %d, want %d", tc.contract.Label(), got, tc.rank)
		}
		roundTrip, ok := ContractByRank(tc.rank)
		if !ok || roundTrip != tc.contract {
			t.Errorf("ContractByRank(%d) = %+v, %v", tc.rank, roundTrip, ok)
		}
	}
}

func TestTenLevelActionIDRoundTrips(t *testing.T) {
	want := Action{Type: ActionBid, Contract: GameContract(10, NoTrump)}
	got, err := ParseActionID(want.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("round trip=%+v, want %+v", got, want)
	}
}

func TestInvalidActionIDsAreIllegalMoves(t *testing.T) {
	for _, actionID := range []string{"forged", "play:ZZ", "dance:AS"} {
		if _, err := ParseActionID(actionID); !errors.Is(err, ErrIllegalAction) {
			t.Errorf("ParseActionID(%q) error = %v, want ErrIllegalAction", actionID, err)
		}
	}
}

func TestNewGameDealsTenEachAndTalon(t *testing.T) {
	game, err := NewGame(Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	for seat, hand := range game.Hands {
		if len(hand) != 10 {
			t.Errorf("seat %d has %d cards", seat, len(hand))
		}
	}
	if len(game.Talon) != 2 {
		t.Fatalf("talon has %d cards", len(game.Talon))
	}
	if game.Current != game.Forehand || game.Phase != PhaseBidding {
		t.Fatalf("new game turn = %d/%d phase=%s", game.Current, game.Forehand, game.Phase)
	}
}

func TestAllPassStartsPlay(t *testing.T) {
	game, _ := NewGame(Deck(), 10, 100)
	for i := 0; i < 3; i++ {
		seat := game.Current
		if err := game.Apply(seat, Action{Type: ActionPass}); err != nil {
			t.Fatal(err)
		}
	}
	if game.Contract != AllPass || game.Phase != PhasePlaying {
		t.Fatalf("contract=%+v phase=%s", game.Contract, game.Phase)
	}
	if game.Current != game.Forehand {
		t.Fatalf("all-pass should start at forehand")
	}
}

func TestAuctionAllowsAnyHigherContract(t *testing.T) {
	game, _ := NewGame(Deck(), 10, 100)
	seat := game.Current
	legal := game.LegalActions(seat)
	for _, action := range legal {
		if action.Type == ActionBid && !action.Contract.Valid() {
			t.Fatalf("opening auction exposed invalid action %+v", action)
		}
	}
	for _, want := range []Action{
		{Type: ActionBid, Contract: GameContract(6, Spades)},
		{Type: ActionBid, Contract: GameContract(8, NoTrump)},
		{Type: ActionBid, Contract: Misere},
		{Type: ActionBid, Contract: GameContract(10, NoTrump)},
	} {
		if !slices.Contains(legal, want) {
			t.Errorf("opening legal actions do not contain %s", want.ID())
		}
	}

	if err := game.Apply(seat, Action{Type: ActionBid, Contract: GameContract(8, Diamonds)}); err != nil {
		t.Fatal(err)
	}
	legal = game.LegalActions(game.Current)
	if slices.Contains(legal, Action{Type: ActionBid, Contract: GameContract(8, Clubs)}) {
		t.Fatal("a lower contract must not be legal")
	}
	if !slices.Contains(legal, Action{Type: ActionBid, Contract: GameContract(10, NoTrump)}) {
		t.Fatal("a bidder must be allowed to jump to any higher contract")
	}
}

func TestSochiAllPassProgressionRaisesMinimumContract(t *testing.T) {
	game, _ := NewGame(Deck(), 10, 100)
	game.AllPassRun = 1
	legal := game.LegalActions(game.Current)
	if slices.Contains(legal, Action{Type: ActionBid, Contract: GameContract(6, Spades)}) {
		t.Fatal("six-level game must not be available after an all-pass deal")
	}
	if !slices.Contains(legal, Action{Type: ActionBid, Contract: GameContract(7, Spades)}) {
		t.Fatal("seven-level game must open after one all-pass deal")
	}

	game.AllPassRun = 2
	legal = game.LegalActions(game.Current)
	if slices.Contains(legal, Action{Type: ActionBid, Contract: GameContract(7, NoTrump)}) {
		t.Fatal("seven-level game must not be available after two consecutive all-pass deals")
	}
	if !slices.Contains(legal, Action{Type: ActionBid, Contract: GameContract(8, Spades)}) {
		t.Fatal("eight-level game must open after two consecutive all-pass deals")
	}
}

func TestAuctionTalonDiscardDeclareAndPassedOutContract(t *testing.T) {
	game, _ := NewGame(Deck(), 10, 100)
	declarer := game.Current
	if err := game.Apply(declarer, Action{Type: ActionBid, Contract: GameContract(6, Spades)}); err != nil {
		t.Fatal(err)
	}
	if err := game.Apply(game.Current, Action{Type: ActionPass}); err != nil {
		t.Fatal(err)
	}
	if err := game.Apply(game.Current, Action{Type: ActionPass}); err != nil {
		t.Fatal(err)
	}
	if game.Phase != PhaseDiscarding || len(game.Hands[declarer]) != 12 {
		t.Fatalf("phase=%s declarer hand=%d", game.Phase, len(game.Hands[declarer]))
	}
	for i := 0; i < 2; i++ {
		card := game.Hands[declarer][0]
		if err := game.Apply(declarer, Action{Type: ActionDiscard, Card: card}); err != nil {
			t.Fatal(err)
		}
	}
	if err := game.Apply(declarer, Action{Type: ActionDeclare, Contract: GameContract(6, Spades)}); err != nil {
		t.Fatal(err)
	}
	for game.Phase == PhaseWhisting {
		if err := game.Apply(game.Current, Action{Type: ActionPass}); err != nil {
			t.Fatal(err)
		}
	}
	if game.Phase != PhaseBetweenDeals {
		t.Fatalf("phase=%s, want between deals", game.Phase)
	}
	if game.Scores[declarer].Pool != 2 {
		t.Fatalf("declarer pool=%d, want 2", game.Scores[declarer].Pool)
	}
}

func TestValidatePlayExplainsFollowSuitAndTrump(t *testing.T) {
	game := Game{
		Phase:       PhasePlaying,
		Current:     1,
		CurrentHand: 1,
		Contract:    GameContract(6, Hearts),
		Hands: [3][]Card{
			nil,
			{{Suit: Clubs, Rank: Ace}, {Suit: Hearts, Rank: Seven}},
			nil,
		},
		CurrentTrick: []PlayedCard{{Seat: 0, Card: Card{Suit: Spades, Rank: Ace}}},
	}
	err := game.ValidateAction(1, Action{Type: ActionPlay, Card: Card{Suit: Clubs, Rank: Ace}})
	if !errors.Is(err, ErrIllegalAction) {
		t.Fatalf("err=%v", err)
	}
	if err == nil || err.Error() != "preferans: illegal action: void in ♠️, so you must play trump ♥️" {
		t.Fatalf("unexpected hint: %v", err)
	}
}

func TestTrickWinnerUsesTrump(t *testing.T) {
	game := Game{
		Contract: GameContract(6, Hearts),
		CurrentTrick: []PlayedCard{
			{Seat: 0, Card: Card{Suit: Spades, Rank: Ace}},
			{Seat: 1, Card: Card{Suit: Hearts, Rank: Seven}},
			{Seat: 2, Card: Card{Suit: Spades, Rank: King}},
		},
	}
	if got := game.trickWinner(); got != 1 {
		t.Fatalf("winner=%d, want trump seat 1", got)
	}
}

func TestOpenWhistLetsSoleWhisterControlBothExposedHands(t *testing.T) {
	game := Game{
		Phase:              PhaseWhisting,
		Forehand:           2,
		Current:            1,
		CurrentHand:        1,
		Declarer:           0,
		Contract:           GameContract(6, Spades),
		Whists:             [3]WhistDecision{},
		DefenseController:  -1,
		HalfWhistOfferedBy: -1,
		HalfWhister:        -1,
		Hands: [3][]Card{
			{{Suit: Hearts, Rank: Ace}},
			{{Suit: Clubs, Rank: Ace}},
			{{Suit: Diamonds, Rank: Seven}},
		},
	}
	if err := game.Apply(1, Action{Type: ActionWhist}); err != nil {
		t.Fatal(err)
	}
	if err := game.Apply(2, Action{Type: ActionPass}); err != nil {
		t.Fatal(err)
	}
	if game.Phase != PhaseWhistMode || game.Current != 1 {
		t.Fatalf("mode choice phase=%s current=%d", game.Phase, game.Current)
	}
	if err := game.Apply(1, Action{Type: ActionOpenWhist}); err != nil {
		t.Fatal(err)
	}
	if game.WhistMode != WhistModeOpen || !game.OpenHands[1] || !game.OpenHands[2] {
		t.Fatalf("open defense state: mode=%s hands=%v", game.WhistMode, game.OpenHands)
	}
	if game.Current != 1 || game.CurrentHand != 2 {
		t.Fatalf("actor=%d hand=%d, want sole whister 1 controlling passer hand 2",
			game.Current, game.CurrentHand)
	}
	legal := game.LegalActions(1)
	want := Action{Type: ActionPlay, Card: Card{Suit: Diamonds, Rank: Seven}}
	if !slices.Contains(legal, want) {
		t.Fatalf("controller legal actions=%v, want passer card %s", legal, want.ID())
	}
	if err := game.Apply(1, want); err != nil {
		t.Fatal(err)
	}
	if len(game.Hands[2]) != 0 || len(game.Hands[1]) != 1 {
		t.Fatalf("open whist removed from wrong hand: %v", game.Hands)
	}
	if got := game.CurrentTrick[0].Seat; got != 2 {
		t.Fatalf("played card attributed to seat %d, want hand owner 2", got)
	}
}

func TestClosedWhistKeepsHandsPrivateAndOwnersInControl(t *testing.T) {
	game := Game{
		Phase:              PhaseWhisting,
		Forehand:           2,
		Current:            1,
		CurrentHand:        1,
		Declarer:           0,
		Contract:           GameContract(6, Hearts),
		DefenseController:  -1,
		HalfWhistOfferedBy: -1,
		HalfWhister:        -1,
	}
	if err := game.Apply(1, Action{Type: ActionWhist}); err != nil {
		t.Fatal(err)
	}
	if err := game.Apply(2, Action{Type: ActionPass}); err != nil {
		t.Fatal(err)
	}
	if err := game.Apply(1, Action{Type: ActionClosedWhist}); err != nil {
		t.Fatal(err)
	}
	if game.WhistMode != WhistModeClosed || game.OpenHands != [3]bool{} {
		t.Fatalf("closed defense state: mode=%s hands=%v", game.WhistMode, game.OpenHands)
	}
	if game.Current != 2 || game.CurrentHand != 2 {
		t.Fatalf("closed defense actor=%d hand=%d", game.Current, game.CurrentHand)
	}
}

func TestMisereOpensDefenderHandsWithoutWhistAuction(t *testing.T) {
	declarerHand := append([]Card(nil), Deck()[:12]...)
	game := Game{
		Phase:              PhaseDiscarding,
		Forehand:           1,
		Current:            0,
		CurrentHand:        0,
		Declarer:           0,
		Auction:            Auction{Highest: Misere, HighestBidder: 0},
		Hands:              [3][]Card{declarerHand, nil, nil},
		DefenseController:  -1,
		HalfWhistOfferedBy: -1,
		HalfWhister:        -1,
	}
	for i := 0; i < 2; i++ {
		if err := game.Apply(0, Action{Type: ActionDiscard, Card: game.Hands[0][0]}); err != nil {
			t.Fatal(err)
		}
	}
	if game.Phase != PhasePlaying || game.Contract != Misere {
		t.Fatalf("misere phase=%s contract=%+v", game.Phase, game.Contract)
	}
	if game.WhistMode != WhistModeOpen || game.OpenHands != [3]bool{false, true, true} {
		t.Fatalf("misere visibility mode=%s hands=%v", game.WhistMode, game.OpenHands)
	}
	if game.DefenseController != -1 || game.Current != 1 || game.CurrentHand != 1 {
		t.Fatalf("misere actor=%d hand=%d controller=%d",
			game.Current, game.CurrentHand, game.DefenseController)
	}
	if !game.HandIsVisibleTo(0, 1) || game.HandIsVisibleTo(1, 0) {
		t.Fatal("misere must expose defenders, not declarer")
	}
}

func TestHalfWhistScoresWithoutArtificialPlay(t *testing.T) {
	game := Game{
		Phase:              PhaseWhisting,
		Deal:               1,
		PoolTarget:         10,
		MaxDeals:           100,
		Current:            1,
		CurrentHand:        1,
		Declarer:           0,
		Contract:           GameContract(6, Spades),
		DefenseController:  -1,
		HalfWhistOfferedBy: -1,
		HalfWhister:        -1,
	}
	if err := game.Apply(1, Action{Type: ActionPass}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(game.LegalActions(2), Action{Type: ActionHalfWhist}) {
		t.Fatal("second defender must be offered half-whist after the first passes")
	}
	if err := game.Apply(2, Action{Type: ActionHalfWhist}); err != nil {
		t.Fatal(err)
	}
	if game.Current != 1 {
		t.Fatalf("first defender must be allowed to return whist; current=%d", game.Current)
	}
	if err := game.Apply(1, Action{Type: ActionPass}); err != nil {
		t.Fatal(err)
	}
	if game.Phase != PhaseBetweenDeals {
		t.Fatalf("accepted half-whist phase=%s", game.Phase)
	}
	if game.Scores[0].Pool != 2 || game.Scores[2].Whists[0] != 4 {
		t.Fatalf("half-whist score declarer=%+v defender=%+v", game.Scores[0], game.Scores[2])
	}
}

func TestMaxDealsNeverForcesPrematureSettlement(t *testing.T) {
	game := Game{
		Phase:      PhasePlaying,
		Deal:       1,
		MaxDeals:   1,
		PoolTarget: 10,
		Declarer:   0,
		Contract:   GameContract(6, Spades),
		Tricks:     [3]int{6, 2, 2},
		Whists:     [3]WhistDecision{WhistUndecided, WhistPlay, WhistPlay},
	}
	if err := game.finishDeal("test"); err != nil {
		t.Fatal(err)
	}
	if game.Phase != PhaseBetweenDeals {
		t.Fatalf("max deal cap prematurely finished an open pool: phase=%s scores=%+v",
			game.Phase, game.Scores)
	}
}

func TestPointsToCoinsPreservesZeroSum(t *testing.T) {
	got := PointsToCoins([3]int{-21, 7, 14}, 10)
	if got[0]+got[1]+got[2] != 0 {
		t.Fatalf("coin deltas are not zero sum: %v", got)
	}
	if got[0] >= 0 || got[2] <= 0 {
		t.Fatalf("unexpected signs: %v", got)
	}
}

func TestPointsToCappedCoinsCannotLoseMoreThanReservedStake(t *testing.T) {
	got := PointsToCappedCoins([3]int{-1000, 400, 600}, 1, 50)
	if got[0]+got[1]+got[2] != 0 {
		t.Fatalf("capped coin deltas are not zero sum: %v", got)
	}
	totalPayout := 0
	for seat, delta := range got {
		if delta < -50 {
			t.Fatalf("seat %d loses %d, more than the 50 coin stake", seat, -delta)
		}
		totalPayout += 50 + delta
	}
	if totalPayout != 150 {
		t.Fatalf("payout=%d, want complete 150 coin pot", totalPayout)
	}
}

func TestRejectsDuplicateDeckCard(t *testing.T) {
	deck := Deck()
	deck[31] = deck[0]
	if _, err := NewGame(deck, 10, 100); !errors.Is(err, ErrInvalidDeck) {
		t.Fatalf("err=%v, want ErrInvalidDeck", err)
	}
}

func TestRandomLegalPlayRemainsValidPastLegacyMaxDeals(t *testing.T) {
	for seed := uint32(1); seed <= 25; seed++ {
		game, err := NewGame(Deck(), 1000, 12)
		if err != nil {
			t.Fatal(err)
		}
		state := seed
		for step := 0; game.Deal <= game.MaxDeals && step < 10_000; step++ {
			if game.Phase == PhaseBetweenDeals {
				deck := Deck()
				offset := int(state % uint32(len(deck)))
				deck = append(deck[offset:], deck[:offset]...)
				if err = game.StartNextDeal(deck); err != nil {
					t.Fatalf("seed %d step %d: start deal: %v", seed, step, err)
				}
				continue
			}
			actions := game.LegalActions(game.Current)
			if len(actions) == 0 {
				t.Fatalf("seed %d step %d: no legal actions in phase %s for seat %d",
					seed, step, game.Phase, game.Current)
			}
			state = state*1664525 + 1013904223
			action := actions[int(state%uint32(len(actions)))]
			if err = game.Apply(game.Current, action); err != nil {
				t.Fatalf("seed %d step %d: legal action %s rejected: %v", seed, step, action.ID(), err)
			}
		}
		if game.Deal <= game.MaxDeals {
			t.Fatalf("seed %d did not play beyond legacy MaxDeals=%d", seed, game.MaxDeals)
		}
		if game.IsFinished() {
			t.Fatalf("seed %d incorrectly settled with open pools at deal %d", seed, game.Deal)
		}
		points := game.FinalPoints()
		if points[0]+points[1]+points[2] != 0 {
			t.Fatalf("seed %d final points are not zero sum: %v", seed, points)
		}
	}
}
