// Copyright 2026 Sneat.app

package preferans

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockIntnSource struct {
	val int
	err error
}

func (m *mockIntnSource) Intn(n int) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	return m.val % n, nil
}

func TestShuffledDeck(t *testing.T) {
	// Success
	deck, err := ShuffledDeck(&mockIntnSource{val: 0})
	require.NoError(t, err)
	assert.Len(t, deck, 32)

	// Error
	_, err = ShuffledDeck(&mockIntnSource{err: errors.New("rng failure")})
	require.Error(t, err)
}

func TestSuitAndRank(t *testing.T) {
	suits := []Suit{Spades, Clubs, Diamonds, Hearts, NoTrump}
	expectedSymbols := []string{"♠️", "♣️", "♦️", "♥️", "NT"}
	expectedCodes := []byte{'s', 'c', 'd', 'h', 'n'}

	for i, s := range suits {
		assert.True(t, s.Valid())
		assert.Equal(t, expectedSymbols[i], s.Symbol())
		assert.Equal(t, expectedCodes[i], s.code())

		parsed, ok := suitFromCode(expectedCodes[i])
		assert.True(t, ok)
		assert.Equal(t, s, parsed)
	}

	invalidSuit := Suit(99)
	assert.False(t, invalidSuit.Valid())
	assert.Equal(t, "?", invalidSuit.Symbol())
	assert.Equal(t, byte('n'), invalidSuit.code())

	_, ok := suitFromCode('z')
	assert.False(t, ok)

	ranks := []Rank{Seven, Eight, Nine, Ten, Jack, Queen, King, Ace}
	expectedRankStrings := []string{"7", "8", "9", "10", "J", "Q", "K", "A"}
	expectedRankCodes := []byte{'7', '8', '9', 'T', 'J', 'Q', 'K', 'A'}

	for i, r := range ranks {
		assert.True(t, r.Valid())
		assert.Equal(t, expectedRankStrings[i], r.String())
		assert.Equal(t, expectedRankCodes[i], r.code())

		parsed, ok := rankFromCode(expectedRankCodes[i])
		assert.True(t, ok)
		assert.Equal(t, r, parsed)
	}

	invalidRank := Rank(99)
	assert.False(t, invalidRank.Valid())
	assert.Equal(t, "?", invalidRank.String())
	assert.Equal(t, byte('A'), invalidRank.code())

	_, ok = rankFromCode('x')
	assert.False(t, ok)
}

func TestCard(t *testing.T) {
	validCard := Card{Suit: Spades, Rank: Ace}
	assert.True(t, validCard.Valid())
	assert.Equal(t, "sA", validCard.Code())
	assert.Equal(t, "A♠️", validCard.Emoji())

	invalidCard := Card{Suit: Suit(99), Rank: Ace}
	assert.False(t, invalidCard.Valid())
	assert.Equal(t, "??", invalidCard.Code())
	assert.Equal(t, "🂠", invalidCard.Emoji())

	// ParseCard
	_, err := ParseCard("x")
	assert.Error(t, err)

	_, err = ParseCard("xx")
	assert.Error(t, err)

	_, err = ParseCard("nx") // NoTrump is not valid for single card
	assert.Error(t, err)

	_, err = ParseCard("sz") // invalid rank
	assert.Error(t, err)

	c, err := ParseCard("sA")
	require.NoError(t, err)
	assert.Equal(t, validCard, c)

	// Deck, SortHand, HasCard, removeCard
	deck := Deck()
	assert.Len(t, deck, 32)
	assert.True(t, HasCard(deck, validCard))
	assert.False(t, HasCard(deck, Card{Suit: Spades, Rank: Rank(5)}))

	hand := []Card{
		{Suit: Hearts, Rank: Seven},
		{Suit: Spades, Rank: King},
		{Suit: Spades, Rank: Ace},
	}
	SortHand(hand)
	assert.Equal(t, Spades, hand[0].Suit)
	assert.Equal(t, Ace, hand[0].Rank)

	remHand, ok := removeCard(hand, Card{Suit: Spades, Rank: Ace})
	assert.True(t, ok)
	assert.Len(t, remHand, 2)

	remHand2, ok := removeCard(hand, Card{Suit: Diamonds, Rank: Ace})
	assert.False(t, ok)
	assert.Len(t, remHand2, 3)
}

func TestContract(t *testing.T) {
	assert.True(t, Misere.Valid())
	assert.Equal(t, "m", Misere.Code())
	assert.Equal(t, "Misère", Misere.Label())
	assert.Equal(t, 15, Misere.Rank())
	assert.Equal(t, 10, ContractValue(Misere))
	assert.Equal(t, 0, DefenderTarget(Misere))

	assert.True(t, AllPass.Valid())
	assert.Equal(t, "ap", AllPass.Code())
	assert.Equal(t, "All-pass", AllPass.Label())
	assert.Equal(t, -1, AllPass.Rank())
	assert.Equal(t, 0, ContractValue(AllPass))
	assert.Equal(t, 0, DefenderTarget(AllPass))

	c6s := GameContract(6, Spades)
	assert.True(t, c6s.Valid())
	assert.Equal(t, "6s", c6s.Code())
	assert.Equal(t, "6♠️", c6s.Label())
	assert.Equal(t, 0, c6s.Rank())
	assert.Equal(t, 2, ContractValue(c6s))
	assert.Equal(t, 4, DefenderTarget(c6s))

	c7h := GameContract(7, Hearts)
	assert.Equal(t, 2, DefenderTarget(c7h))

	c8d := GameContract(8, Diamonds)
	assert.Equal(t, 1, DefenderTarget(c8d))

	c9c := GameContract(9, Clubs)
	assert.Equal(t, 1, DefenderTarget(c9c))

	c10n := GameContract(10, NoTrump)
	assert.Equal(t, 1, DefenderTarget(c10n))

	invalidContract := Contract{Kind: "invalid"}
	assert.False(t, invalidContract.Valid())
	assert.Equal(t, "?", invalidContract.Code())
	assert.Equal(t, "Unknown", invalidContract.Label())
	assert.Equal(t, -1, invalidContract.Rank())
	assert.Equal(t, 0, ContractValue(invalidContract))
	assert.Equal(t, 0, DefenderTarget(invalidContract))
	assert.Equal(t, 0, DefenderTarget(GameContract(5, Spades)))

	// ParseContract
	p, err := ParseContract("m")
	require.NoError(t, err)
	assert.Equal(t, Misere, p)

	p, err = ParseContract("ap")
	require.NoError(t, err)
	assert.Equal(t, AllPass, p)

	_, err = ParseContract("a")
	assert.Error(t, err)
	_, err = ParseContract("1000s")
	assert.Error(t, err)
	_, err = ParseContract("Xs")
	assert.Error(t, err)
	_, err = ParseContract("6x")
	assert.Error(t, err)
	_, err = ParseContract("5s")
	assert.Error(t, err)

	p, err = ParseContract("6s")
	require.NoError(t, err)
	assert.Equal(t, c6s, p)

	// ContractByRank
	for r := 0; r <= 25; r++ {
		c, ok := ContractByRank(r)
		assert.True(t, ok)
		assert.True(t, c.Valid())
	}
	_, ok := ContractByRank(-1)
	assert.False(t, ok)
	_, ok = ContractByRank(26)
	assert.False(t, ok)

	// NextContract
	next, ok := NextContract(invalidContract)
	assert.True(t, ok)
	assert.Equal(t, c6s, next)

	next, ok = NextContract(c10n)
	assert.False(t, ok)

	next, ok = NextContract(c6s)
	assert.True(t, ok)
	assert.Equal(t, GameContract(6, Clubs), next)
}

func TestAction(t *testing.T) {
	c6s := GameContract(6, Spades)
	sA := Card{Suit: Spades, Rank: Ace}

	actions := []struct {
		act      Action
		id       string
		label    string
		parseStr string
	}{
		{Action{Type: ActionPass}, "pass", "Pass", "pass"},
		{Action{Type: ActionWhist}, "whist", "Whist", "whist"},
		{Action{Type: ActionHalfWhist}, "half_whist", "Half-whist", "half_whist"},
		{Action{Type: ActionOpenWhist}, "open_whist", "Play open", "open_whist"},
		{Action{Type: ActionClosedWhist}, "closed_whist", "Play closed", "closed_whist"},
		{Action{Type: ActionBid, Contract: c6s}, "bid:6s", "Bid 6♠️", "bid:6s"},
		{Action{Type: ActionDeclare, Contract: c6s}, "declare:6s", "Play 6♠️", "declare:6s"},
		{Action{Type: ActionDiscard, Card: sA}, "discard:sA", "Discard A♠️", "discard:sA"},
		{Action{Type: ActionPlay, Card: sA}, "play:sA", "A♠️", "play:sA"},
		{Action{Type: ActionType("unknown")}, "?", "Unknown", ""},
	}

	for _, tc := range actions {
		assert.Equal(t, tc.id, tc.act.ID())
		assert.Equal(t, tc.label, tc.act.Label())
		if tc.parseStr != "" {
			parsed, err := ParseActionID(tc.parseStr)
			require.NoError(t, err)
			assert.Equal(t, tc.act, parsed)
		}
	}

	// ParseActionID errors
	_, err := ParseActionID("bad")
	assert.Error(t, err)
	_, err = ParseActionID("bid:invalid")
	assert.Error(t, err)
	_, err = ParseActionID("play:invalid")
	assert.Error(t, err)
	_, err = ParseActionID("unknown:foo")
	assert.Error(t, err)
}

func TestGameAndValidation(t *testing.T) {
	// Deck validation in NewGame
	_, err := NewGame(nil, 0, 0)
	assert.Error(t, err)

	shortDeck := Deck()[:30]
	_, err = NewGame(shortDeck, 0, 0)
	assert.Error(t, err)

	dupDeck := Deck()
	dupDeck[0] = dupDeck[1]
	_, err = NewGame(dupDeck, 0, 0)
	assert.Error(t, err)

	invalidCardDeck := Deck()
	invalidCardDeck[0].Rank = Rank(99)
	_, err = NewGame(invalidCardDeck, 0, 0)
	assert.Error(t, err)

	deck := Deck()
	g, err := NewGame(deck, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 10, g.PoolTarget)
	assert.Equal(t, 100, g.MaxDeals)

	// StartNextDeal when finished or not between deals
	assert.Error(t, g.StartNextDeal(deck)) // currently in bidding

	g.Phase = PhaseFinished
	assert.Error(t, g.StartNextDeal(deck))
	assert.True(t, g.IsFinished())

	// PlayingHand & HandIsVisibleTo
	g.Phase = PhaseBetweenDeals
	assert.Equal(t, g.Current, g.PlayingHand())

	g.Phase = PhasePlaying
	g.CurrentHand = 1
	assert.Equal(t, 1, g.PlayingHand())

	assert.False(t, g.HandIsVisibleTo(-1, 0))
	assert.False(t, g.HandIsVisibleTo(0, -1))
	assert.True(t, g.HandIsVisibleTo(0, 0))
	assert.False(t, g.HandIsVisibleTo(0, 1))
	g.OpenHands[1] = true
	assert.True(t, g.HandIsVisibleTo(0, 1))

	// defenders
	g.Declarer = -1
	assert.Nil(t, g.defenders())
	g.Declarer = 0
	assert.Equal(t, []int{1, 2}, g.defenders())

	// nextAuctionSeat
	g.Auction.Passed = [3]bool{false, true, true}
	assert.Equal(t, 0, g.nextAuctionSeat(0))
}

func TestLegalActionsAndValidation(t *testing.T) {
	deck := Deck()
	g, err := NewGame(deck, 10, 10)
	require.NoError(t, err)

	// LegalActions bounds / state checks
	assert.Nil(t, g.LegalActions(-1))
	assert.Nil(t, g.LegalActions(3))
	assert.Nil(t, g.LegalActions(g.Current+1)) // not their turn

	g.Phase = PhaseFinished
	assert.Nil(t, g.LegalActions(g.Current))
	assert.Error(t, g.ValidateAction(g.Current, Action{Type: ActionPass}))

	// PhaseDiscarding
	g.Phase = PhaseDiscarding
	g.Current = 0
	g.Hands[0] = []Card{{Suit: Spades, Rank: Ace}, {Suit: Hearts, Rank: King}}
	acts := g.LegalActions(0)
	assert.Len(t, acts, 2)

	// PhaseDeclaring
	g.Phase = PhaseDeclaring
	g.Auction.Highest = GameContract(6, Spades)
	acts = g.LegalActions(0)
	assert.NotEmpty(t, acts)

	// PhaseWhisting with HalfWhist
	g.Phase = PhaseWhisting
	g.Contract = GameContract(6, Spades)
	g.Declarer = 0
	g.Whists = [3]WhistDecision{WhistUndecided, WhistPass, WhistUndecided}
	g.HalfWhistOfferedBy = -1
	g.Current = 2
	acts = g.LegalActions(2)
	assert.Contains(t, acts, Action{Type: ActionHalfWhist})

	// PhaseWhistMode
	g.Phase = PhaseWhistMode
	acts = g.LegalActions(2)
	assert.Equal(t, []Action{{Type: ActionOpenWhist}, {Type: ActionClosedWhist}}, acts)

	// PhasePlaying
	g.Phase = PhasePlaying
	g.CurrentHand = -1
	assert.Nil(t, g.LegalActions(2))

	g.CurrentHand = 2
	g.Hands[2] = []Card{{Suit: Clubs, Rank: Seven}}
	acts = g.LegalActions(2)
	assert.Equal(t, []Action{{Type: ActionPlay, Card: Card{Suit: Clubs, Rank: Seven}}}, acts)

	// default unknown phase
	g.Phase = Phase("unknown")
	assert.Nil(t, g.LegalActions(2))

	// ValidateAction
	g.Phase = PhasePlaying
	g.Current = 2
	g.CurrentHand = 2
	assert.Error(t, g.ValidateAction(1, Action{Type: ActionPass})) // not turn

	// Must follow suit error
	g.CurrentTrick = []PlayedCard{{Seat: 0, Card: Card{Suit: Spades, Rank: Seven}}}
	g.Hands[2] = []Card{
		{Suit: Spades, Rank: Ace},
		{Suit: Hearts, Rank: King},
	}
	err = g.ValidateAction(2, Action{Type: ActionPlay, Card: Card{Suit: Hearts, Rank: King}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "you must follow")

	// Must trump error
	g.Contract = GameContract(6, Diamonds)
	g.Hands[2] = []Card{
		{Suit: Diamonds, Rank: Ace},
		{Suit: Hearts, Rank: King},
	}
	err = g.ValidateAction(2, Action{Type: ActionPlay, Card: Card{Suit: Hearts, Rank: King}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "so you must play trump")
}

func TestLegalBidsEdgeCases(t *testing.T) {
	deck := Deck()
	g, err := NewGame(deck, 10, 10)
	require.NoError(t, err)

	// Sochi progression after consecutive all-pass deals
	g.AllPassRun = 1
	bids := g.legalBids(g.Current)
	assert.Equal(t, GameContract(7, Spades), bids[1].Contract)

	g.AllPassRun = 3
	bids = g.legalBids(g.Current)
	assert.Equal(t, GameContract(8, Spades), bids[1].Contract)

	// hasBidMisere binding
	g.Auction.History = []AuctionCall{{Seat: 0, Action: Action{Type: ActionBid, Contract: Misere}}}
	g.Auction.HighestBidder = 1
	bids = g.legalBids(0)
	assert.Equal(t, []Action{{Type: ActionPass}}, bids)

	// Forehand holding at equality
	g.Auction.History = nil
	g.Auction.Highest = GameContract(7, Spades)
	g.Auction.HighestBidder = 1
	g.Forehand = 0
	bids = g.legalBids(0)
	assert.Contains(t, bids, Action{Type: ActionBid, Contract: GameContract(7, Spades)})

	// Misere available when not called yet and rank > highest
	g.Auction.Called[2] = false
	bids = g.legalBids(2)
	assert.Contains(t, bids, Action{Type: ActionBid, Contract: Misere})

	// nextNormalAuctionContract at highest limit
	_, ok := nextNormalAuctionContract(GameContract(10, NoTrump))
	assert.False(t, ok)
}

func TestApplyEdgeCases(t *testing.T) {
	deck := Deck()
	g, err := NewGame(deck, 10, 10)
	require.NoError(t, err)

	// Apply unsupported phase
	g.Phase = PhaseBetweenDeals
	assert.Error(t, g.Apply(0, Action{Type: ActionPass}))

	// Apply discard errors
	g.Phase = PhaseDiscarding
	g.Current = 0
	g.Hands[0] = []Card{{Suit: Spades, Rank: Seven}}
	assert.Error(t, g.applyDiscard(0, Card{Suit: Hearts, Rank: Ace}))

	// Discard on Misere starts misere play
	g.Auction.Highest = Misere
	g.Hands[0] = []Card{{Suit: Spades, Rank: Seven}, {Suit: Spades, Rank: Eight}}
	require.NoError(t, g.applyDiscard(0, Card{Suit: Spades, Rank: Seven}))
	require.NoError(t, g.applyDiscard(0, Card{Suit: Spades, Rank: Eight}))
	assert.Equal(t, PhasePlaying, g.Phase)
	assert.Equal(t, Misere, g.Contract)

	// applyWhist with half whist offer and rejection
	g.Phase = PhaseWhisting
	g.Declarer = 0
	g.Contract = GameContract(6, Spades)
	g.HalfWhistOfferedBy = 1
	g.Current = 2
	require.NoError(t, g.applyWhist(2, Action{Type: ActionWhist}))
	assert.Equal(t, PhaseWhistMode, g.Phase)

	// applyWhistMode errors
	assert.Error(t, g.applyWhistMode(2, Action{Type: ActionPass}))

	// startWhistModeChoice error
	assert.Error(t, g.startWhistModeChoice(-1))
	assert.Error(t, g.startWhistModeChoice(0)) // 0 did not play whist

	// applyCard not in hand error
	g.Phase = PhasePlaying
	g.CurrentHand = 0
	g.Hands[0] = []Card{{Suit: Spades, Rank: Seven}}
	assert.Error(t, g.applyCard(0, Card{Suit: Hearts, Rank: Ace}))

	// AllPass trick leader in first 3 tricks
	g.Contract = AllPass
	g.TrickNumber = 1
	g.Forehand = 0
	g.Hands = [3][]Card{
		{{Suit: Spades, Rank: Seven}},
		{{Suit: Spades, Rank: Eight}},
		{{Suit: Spades, Rank: Nine}},
	}
	g.CurrentTrick = []PlayedCard{
		{Seat: 0, Card: Card{Suit: Spades, Rank: Seven}},
		{Seat: 1, Card: Card{Suit: Spades, Rank: Eight}},
	}
	g.CurrentHand = 2
	require.NoError(t, g.applyCard(2, Card{Suit: Spades, Rank: Nine}))
	assert.Equal(t, 0, g.Leader)

	// Both defenders whist -> WhistModeClosed and startPlay
	g.Phase = PhaseWhisting
	g.Declarer = 0
	g.Contract = GameContract(6, Spades)
	g.Whists = [3]WhistDecision{WhistUndecided, WhistUndecided, WhistUndecided}
	g.HalfWhistOfferedBy = -1
	g.Current = 1
	require.NoError(t, g.applyWhist(1, Action{Type: ActionWhist}))
	assert.Equal(t, 2, g.Current)
	require.NoError(t, g.applyWhist(2, Action{Type: ActionWhist}))
	assert.Equal(t, PhasePlaying, g.Phase)
	assert.Equal(t, WhistModeClosed, g.WhistMode)

	// trickWinner in AllPass when no played card matches required talon suit
	g.Contract = AllPass
	g.TrickNumber = 0
	g.Talon = []Card{{Suit: Spades, Rank: Ace}, {Suit: Spades, Rank: King}}
	g.CurrentTrick = []PlayedCard{
		{Seat: 0, Card: Card{Suit: Clubs, Rank: Seven}},
		{Seat: 1, Card: Card{Suit: Clubs, Rank: Eight}},
		{Seat: 2, Card: Card{Suit: Clubs, Rank: Nine}},
	}
	assert.Equal(t, 2, g.trickWinner())
}

func TestScoreAndPoints(t *testing.T) {
	var g Game
	g.HalfWhister = -1
	g.HalfWhistOfferedBy = -1
	g.Declarer = -1
	g.PoolTarget = 10

	// finishDeal error on invalid scoreDeal
	g.Contract = Contract{Kind: "invalid"}
	assert.Error(t, g.finishDeal(DealEndCompleted))
	assert.Error(t, g.scoreDeal())
	assert.Error(t, g.finishMadeDealWithoutPlay(DealEndCompleted))

	// AllPass scoring with consecutive run
	g.Contract = AllPass
	g.AllPassRun = 3
	g.Tricks = [3]int{0, 5, 5}
	require.NoError(t, g.scoreDeal())
	assert.Equal(t, 3, g.Scores[0].Pool)
	assert.Equal(t, 15, g.Scores[1].Mountain)
	assert.Equal(t, 15, g.Scores[2].Mountain)

	// Misere scoring
	g.Contract = Misere
	g.Declarer = 0
	g.Tricks = [3]int{0, 5, 5}
	require.NoError(t, g.scoreDeal())
	assert.Equal(t, 10, g.Scores[0].Pool)

	g.Tricks = [3]int{2, 4, 4}
	require.NoError(t, g.scoreDeal())
	assert.Equal(t, 20, g.Scores[0].Mountain)

	// Game scoring with undertricks and defenders whisting (2 whisters with quota shortfall)
	g.Scores = [3]Score{}
	g.Contract = GameContract(6, Spades)
	g.Declarer = 0
	g.Tricks = [3]int{6, 0, 4} // declarer made, defender 1 (quota 2) got 0 tricks -> penalty
	g.Whists = [3]WhistDecision{WhistUndecided, WhistPlay, WhistPlay}
	require.NoError(t, g.scoreDeal())
	assert.Equal(t, 2, g.Scores[0].Pool)
	assert.Equal(t, 4, g.Scores[1].Mountain) // (2-0)*2

	// Whist count == 1 with defender tricks < target
	g.Scores = [3]Score{}
	g.Contract = GameContract(6, Spades)
	g.Declarer = 0
	g.Tricks = [3]int{8, 2, 0} // target is 4, defender tricks = 2 < 4
	g.Whists = [3]WhistDecision{WhistUndecided, WhistPlay, WhistPass}
	require.NoError(t, g.scoreDeal())
	assert.Equal(t, 4, g.Scores[1].Mountain) // (4-2)*2

	// addPool American-aid with all pools closed reducing mountain
	g.Scores = [3]Score{
		{Pool: 10, Mountain: 20},
		{Pool: 10, Mountain: 0},
		{Pool: 10, Mountain: 0},
	}
	g.addPool(0, 5)
	assert.Equal(t, 15, g.Scores[0].Mountain)

	g.addPool(0, 20)
	assert.Equal(t, 0, g.Scores[0].Mountain)

	g.addPool(0, -1) // no-op

	// DealHistory overflow
	g.DealHistory = make([]DealSummary, MaxDealHistoryLength+2)
	require.NoError(t, g.completeDeal(DealEndCompleted))
	assert.LessOrEqual(t, len(g.DealHistory), MaxDealHistoryLength)

	// PointsToCoins & CappedCoins
	pts := [3]int{100, -50, -50}
	coins := PointsToCoins(pts, 0) // default 10
	assert.Equal(t, 0, coins[0]+coins[1]+coins[2])

	// Round off adjustments in PointsToCoins with best != 0
	_ = PointsToCoins([3]int{15, 35, -50}, 10)  // sum > 0 with best = 1
	_ = PointsToCoins([3]int{-15, -35, 50}, 10) // sum < 0 with best = 1

	// FinalPoints rounding: sum < 0 (normal) and sum > 0 (via negative mountain)
	g.Scores = [3]Score{
		{Mountain: 1},
		{Mountain: 2},
		{Mountain: 3},
	}
	fp := g.FinalPoints()
	assert.Equal(t, 0, fp[0]+fp[1]+fp[2])

	g.Scores = [3]Score{
		{Mountain: -2},
		{Mountain: 0},
		{Mountain: 0},
	}
	fp = g.FinalPoints()
	assert.Equal(t, 0, fp[0]+fp[1]+fp[2])

	// CappedCoins edge cases
	assert.Equal(t, [3]int{}, PointsToCappedCoins(pts, 10, 0))
	assert.Equal(t, coins, PointsToCappedCoins(pts, 10, 100))

	// Scaling loss > stake with sum < 0 rounding adjustment
	capped := PointsToCappedCoins([3]int{190, 110, -300}, 10, 10)
	assert.Equal(t, 0, capped[0]+capped[1]+capped[2])

	// largest / smallest position
	assert.Equal(t, 1, largestCoinPosition([3]int{1, 10, 5}))
	assert.Equal(t, 2, smallestCoinPosition([3]int{1, 10, -5}))
}
