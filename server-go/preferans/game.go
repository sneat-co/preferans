// Copyright 2026 Sneat.app

package preferans

import (
	"errors"
	"fmt"
)

const (
	PlayerCount          = 3
	MaxDealHistoryLength = 12
)

type Phase string

const (
	PhaseBidding      Phase = "bidding"
	PhaseDiscarding   Phase = "discarding"
	PhaseDeclaring    Phase = "declaring"
	PhaseWhisting     Phase = "whisting"
	PhaseWhistMode    Phase = "whist_mode"
	PhasePlaying      Phase = "playing"
	PhaseBetweenDeals Phase = "between_deals"
	PhaseFinished     Phase = "finished"
)

var (
	ErrNotYourTurn   = errors.New("preferans: not this player's turn")
	ErrIllegalAction = errors.New("preferans: illegal action")
	ErrGameFinished  = errors.New("preferans: game is finished")
	ErrInvalidState  = errors.New("preferans: invalid game state")
	ErrInvalidDeck   = errors.New("preferans: invalid deck")
)

type AuctionCall struct {
	Seat   int    `json:"seat"`
	Action Action `json:"action"`
}

type Auction struct {
	Highest       Contract      `json:"highest"`
	HighestBidder int           `json:"highestBidder"`
	Passed        [3]bool       `json:"passed"`
	Called        [3]bool       `json:"called"`
	History       []AuctionCall `json:"history,omitempty"`
}

type WhistDecision string

const (
	WhistUndecided WhistDecision = ""
	WhistPass      WhistDecision = "pass"
	WhistPlay      WhistDecision = "whist"
)

type WhistMode string

const (
	WhistModeNone   WhistMode = ""
	WhistModeClosed WhistMode = "closed"
	WhistModeOpen   WhistMode = "open"
)

type PlayedCard struct {
	Seat int  `json:"seat"`
	Card Card `json:"card"`
}

// DealEndReason is stable game-domain data. Presentation layers turn it into
// complete localized sentences instead of persisting player-facing prose.
type DealEndReason string

const (
	DealEndAllTricksPlayed   DealEndReason = "all_tricks_played"
	DealEndDefendersPassed   DealEndReason = "defenders_passed"
	DealEndHalfWhistAccepted DealEndReason = "half_whist_accepted"
	// DealEndCompleted is the safe compatibility fallback for an old or
	// unrecognized persisted Description.
	DealEndCompleted DealEndReason = "completed"
)

func (r DealEndReason) Valid() bool {
	switch r {
	case DealEndAllTricksPlayed, DealEndDefendersPassed, DealEndHalfWhistAccepted, DealEndCompleted:
		return true
	default:
		return false
	}
}

type DealSummary struct {
	Deal     int           `json:"deal"`
	Contract Contract      `json:"contract"`
	Declarer int           `json:"declarer"`
	Tricks   [3]int        `json:"tricks"`
	Reason   DealEndReason `json:"reason,omitempty"`
	// Description is read only for compatibility with games persisted before
	// structured reasons were introduced. New deals never write it, and it is
	// never exposed directly to players.
	Description string `json:"description,omitempty"`
}

type Score struct {
	Pool     int    `json:"pool"`
	Mountain int    `json:"mountain"`
	Whists   [3]int `json:"whists"`
}

type Game struct {
	Phase      Phase `json:"phase"`
	Deal       int   `json:"deal"`
	MaxDeals   int   `json:"maxDeals"`
	PoolTarget int   `json:"poolTarget"`

	Dealer   int `json:"dealer"`
	Forehand int `json:"forehand"`
	// Current is the player who must submit the next action. CurrentHand is
	// normally the same seat, except that a sole defender playing open whist
	// controls both exposed defender hands.
	Current     int `json:"current"`
	CurrentHand int `json:"currentHand"`

	Hands   [3][]Card `json:"hands"`
	Talon   []Card    `json:"talon"`
	Discard []Card    `json:"discard,omitempty"`

	Auction   Auction          `json:"auction"`
	Declarer  int              `json:"declarer"`
	Contract  Contract         `json:"contract"`
	Whists    [3]WhistDecision `json:"whists"`
	WhistMode WhistMode        `json:"whistMode,omitempty"`
	// DefenseController is the sole whister who controls both defender hands
	// in open play. It is -1 in closed play and on misère.
	DefenseController int     `json:"defenseController"`
	OpenHands         [3]bool `json:"openHands,omitempty"`
	// MisereDefensePending records the one timing exception for open
	// defense: when the declarer is forehand, defender hands stay closed
	// until the declarer has made the first lead.
	MisereDefensePending bool `json:"misereDefensePending,omitempty"`
	HalfWhistOfferedBy   int  `json:"halfWhistOfferedBy"`
	HalfWhister          int  `json:"halfWhister"`

	Leader       int          `json:"leader"`
	CurrentTrick []PlayedCard `json:"currentTrick,omitempty"`
	LastTrick    []PlayedCard `json:"lastTrick,omitempty"`
	TrickNumber  int          `json:"trickNumber"`
	Tricks       [3]int       `json:"tricks"`

	AllPassRun int          `json:"allPassRun"`
	Scores     [3]Score     `json:"scores"`
	LastDeal   *DealSummary `json:"lastDeal,omitempty"`
	// DealHistory is stored in chronological order (oldest first). Keeping a
	// bounded ledger makes recent table history durable without letting a long
	// pool grow the persisted game record indefinitely.
	DealHistory []DealSummary `json:"dealHistory,omitempty"`
}

func NewGame(deck []Card, poolTarget, maxDeals int) (Game, error) {
	if poolTarget <= 0 {
		poolTarget = 10
	}
	if maxDeals <= 0 {
		maxDeals = 100
	}
	game := Game{
		Phase:              PhaseBetweenDeals,
		PoolTarget:         poolTarget,
		MaxDeals:           maxDeals,
		Dealer:             0,
		Declarer:           -1,
		Current:            -1,
		CurrentHand:        -1,
		DefenseController:  -1,
		HalfWhistOfferedBy: -1,
		HalfWhister:        -1,
	}
	if err := game.StartNextDeal(deck); err != nil {
		return Game{}, err
	}
	return game, nil
}

// StartNextDeal starts the next deal from a caller-shuffled 32-card deck.
func (g *Game) StartNextDeal(deck []Card) error {
	if g.Phase == PhaseFinished {
		return ErrGameFinished
	}
	if g.Phase != PhaseBetweenDeals {
		return fmt.Errorf("%w: cannot deal during %s", ErrInvalidState, g.Phase)
	}
	if err := validateDeck(deck); err != nil {
		return err
	}
	if g.Deal > 0 {
		g.Dealer = (g.Dealer + 1) % PlayerCount
	}
	g.Deal++
	g.Forehand = (g.Dealer + 1) % PlayerCount
	g.Current = g.Forehand
	g.CurrentHand = g.Forehand
	g.Declarer = -1
	g.Contract = Contract{}
	g.Auction = Auction{HighestBidder: -1}
	g.Whists = [3]WhistDecision{}
	g.WhistMode = WhistModeNone
	g.DefenseController = -1
	g.OpenHands = [3]bool{}
	g.MisereDefensePending = false
	g.HalfWhistOfferedBy = -1
	g.HalfWhister = -1
	g.Hands = [3][]Card{}
	g.Talon = nil
	g.Discard = nil
	g.CurrentTrick = nil
	g.LastTrick = nil
	g.TrickNumber = 0
	g.Tricks = [3]int{}
	g.Leader = g.Forehand
	g.Phase = PhaseBidding

	order := []int{g.Forehand, (g.Forehand + 1) % 3, (g.Forehand + 2) % 3}
	cursor := 0
	for _, seat := range order {
		g.Hands[seat] = append(g.Hands[seat], deck[cursor:cursor+2]...)
		cursor += 2
	}
	g.Talon = append(g.Talon, deck[cursor:cursor+2]...)
	cursor += 2
	for round := 0; round < 4; round++ {
		for _, seat := range order {
			g.Hands[seat] = append(g.Hands[seat], deck[cursor:cursor+2]...)
			cursor += 2
		}
	}
	for seat := range g.Hands {
		SortHand(g.Hands[seat])
	}
	return nil
}

func validateDeck(deck []Card) error {
	if len(deck) != 32 {
		return fmt.Errorf("%w: got %d cards, want 32", ErrInvalidDeck, len(deck))
	}
	seen := make(map[Card]struct{}, 32)
	for _, card := range deck {
		if !card.Valid() {
			return fmt.Errorf("%w: invalid card %+v", ErrInvalidDeck, card)
		}
		if _, ok := seen[card]; ok {
			return fmt.Errorf("%w: duplicate %s", ErrInvalidDeck, card.Code())
		}
		seen[card] = struct{}{}
	}
	return nil
}

func (g Game) IsFinished() bool { return g.Phase == PhaseFinished }

// PlayingHand returns the seat whose cards must be used for the next play.
// It can differ from Current during an open whist.
func (g Game) PlayingHand() int {
	if g.Phase == PhasePlaying {
		return g.CurrentHand
	}
	return g.Current
}

func (g Game) HandIsVisibleTo(viewer, handSeat int) bool {
	if handSeat < 0 || handSeat >= PlayerCount || viewer < 0 || viewer >= PlayerCount {
		return false
	}
	return viewer == handSeat || g.OpenHands[handSeat]
}

func nextSeat(seat int) int { return (seat + 1) % PlayerCount }

func (g *Game) nextAuctionSeat(from int) int {
	for candidate := nextSeat(from); candidate != from; candidate = nextSeat(candidate) {
		if !g.Auction.Passed[candidate] {
			return candidate
		}
	}
	return from
}

func (g Game) passedCount() int {
	count := 0
	for _, passed := range g.Auction.Passed {
		if passed {
			count++
		}
	}
	return count
}

func (g Game) defenders() []int {
	if g.Declarer < 0 {
		return nil
	}
	return []int{nextSeat(g.Declarer), nextSeat(nextSeat(g.Declarer))}
}

func (g Game) whistCount() int {
	count := 0
	for _, decision := range g.Whists {
		if decision == WhistPlay {
			count++
		}
	}
	return count
}
