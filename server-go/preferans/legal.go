// Copyright 2026 Sneat.app

package preferans

import (
	"fmt"
	"slices"
)

func (g Game) LegalActions(seat int) []Action {
	if seat < 0 || seat >= PlayerCount || g.Phase == PhaseFinished || seat != g.Current {
		return nil
	}
	switch g.Phase {
	case PhaseBidding:
		return g.legalBids(seat)
	case PhaseDiscarding:
		actions := make([]Action, len(g.Hands[seat]))
		for i, card := range g.Hands[seat] {
			actions[i] = Action{Type: ActionDiscard, Card: card}
		}
		return actions
	case PhaseDeclaring:
		var actions []Action
		for rank := g.Auction.Highest.Rank(); rank <= 25; rank++ {
			contract, ok := ContractByRank(rank)
			if ok && contract.Kind == ContractGame {
				actions = append(actions, Action{Type: ActionDeclare, Contract: contract})
			}
		}
		return actions
	case PhaseWhisting:
		actions := []Action{{Type: ActionPass}, {Type: ActionWhist}}
		if g.HalfWhistOfferedBy < 0 &&
			g.Contract.Kind == ContractGame &&
			(g.Contract.Level == 6 || g.Contract.Level == 7) {
			firstDefender := nextSeat(g.Declarer)
			secondDefender := nextSeat(firstDefender)
			if seat == secondDefender && g.Whists[firstDefender] == WhistPass {
				actions = append(actions, Action{Type: ActionHalfWhist})
			}
		}
		return actions
	case PhaseWhistMode:
		return []Action{{Type: ActionOpenWhist}, {Type: ActionClosedWhist}}
	case PhasePlaying:
		if g.CurrentHand < 0 || g.CurrentHand >= PlayerCount {
			return nil
		}
		cards := g.legalCards(g.CurrentHand)
		actions := make([]Action, len(cards))
		for i, card := range cards {
			actions[i] = Action{Type: ActionPlay, Card: card}
		}
		return actions
	default:
		return nil
	}
}

func (g Game) legalBids(seat int) []Action {
	actions := []Action{{Type: ActionPass}}
	if g.hasBidMisere(seat) && g.Auction.HighestBidder != seat {
		// Cabal misère is binding. Once another player outbids it with a
		// nine- or ten-level game, its bidder may not convert to a normal game.
		return actions
	}
	if !g.Auction.Highest.Valid() {
		// Sochi progression after consecutive all-pass deals: a seven-level
		// contract is required after the first, and an eight-level contract
		// after the second and later consecutive all-pass deals.
		minimumLevel := 6 + g.AllPassRun
		if minimumLevel > 8 {
			minimumLevel = 8
		}
		actions = append(actions, Action{
			Type:     ActionBid,
			Contract: GameContract(minimumLevel, Spades),
		})
		// Cabal misère is a separate opening call. It is available at any
		// auction floor, but only before this player has made a normal bid.
		if !g.Auction.Called[seat] {
			actions = append(actions, Action{Type: ActionBid, Contract: Misere})
		}
		return actions
	}

	highest := g.Auction.Highest
	if highest.Kind == ContractGame &&
		seat == g.Forehand &&
		g.Auction.HighestBidder != seat {
		// Forehand may hold an opponent's normal game at equality. Misère is
		// never held at equality.
		actions = append(actions, Action{Type: ActionBid, Contract: highest})
	}
	if next, ok := nextNormalAuctionContract(highest); ok {
		actions = append(actions, Action{Type: ActionBid, Contract: next})
	}
	// A player's first non-pass call may always be Misère while it still
	// outranks the standing bid. It is not part of the stepwise normal-game
	// ladder and therefore does not make normal jump bids legal.
	if !g.Auction.Called[seat] && Misere.Rank() > highest.Rank() {
		actions = append(actions, Action{Type: ActionBid, Contract: Misere})
	}
	return actions
}

func (g Game) hasBidMisere(seat int) bool {
	for _, call := range g.Auction.History {
		if call.Seat == seat &&
			call.Action.Type == ActionBid &&
			call.Action.Contract.Kind == ContractMisere {
			return true
		}
	}
	return false
}

func nextNormalAuctionContract(highest Contract) (Contract, bool) {
	for rank := highest.Rank() + 1; rank <= GameContract(10, NoTrump).Rank(); rank++ {
		contract, ok := ContractByRank(rank)
		if ok && contract.Kind == ContractGame {
			return contract, true
		}
	}
	return Contract{}, false
}

func (g Game) requiredSuit() (Suit, bool) {
	if g.Contract.Kind == ContractAllPass && g.TrickNumber < 2 && len(g.Talon) == 2 {
		return g.Talon[g.TrickNumber].Suit, true
	}
	if len(g.CurrentTrick) > 0 {
		return g.CurrentTrick[0].Card.Suit, true
	}
	return 0, false
}

func (g Game) legalCards(seat int) []Card {
	hand := g.Hands[seat]
	required, hasRequired := g.requiredSuit()
	if !hasRequired {
		return append([]Card(nil), hand...)
	}
	var matching []Card
	for _, card := range hand {
		if card.Suit == required {
			matching = append(matching, card)
		}
	}
	if len(matching) > 0 {
		return matching
	}

	if g.Contract.Kind == ContractGame && g.Contract.Strain != NoTrump {
		var trumps []Card
		for _, card := range hand {
			if card.Suit == g.Contract.Strain {
				trumps = append(trumps, card)
			}
		}
		if len(trumps) > 0 {
			return trumps
		}
	}
	return append([]Card(nil), hand...)
}

func (g Game) ValidateAction(seat int, action Action) error {
	if g.Phase == PhaseFinished {
		return ErrGameFinished
	}
	if seat != g.Current {
		return fmt.Errorf("%w: waiting for seat %d", ErrNotYourTurn, g.Current)
	}
	legal := g.LegalActions(seat)
	if slices.Contains(legal, action) {
		return nil
	}
	handSeat := seat
	if g.Phase == PhasePlaying {
		handSeat = g.CurrentHand
	}
	if action.Type == ActionPlay && HasCard(g.Hands[handSeat], action.Card) {
		required, hasRequired := g.requiredSuit()
		if hasRequired {
			for _, card := range g.Hands[handSeat] {
				if card.Suit == required {
					return fmt.Errorf("%w: you must follow %s", ErrIllegalAction, required.Symbol())
				}
			}
			if g.Contract.Kind == ContractGame && g.Contract.Strain != NoTrump {
				for _, card := range g.Hands[handSeat] {
					if card.Suit == g.Contract.Strain {
						return fmt.Errorf("%w: void in %s, so you must play trump %s",
							ErrIllegalAction, required.Symbol(), g.Contract.Strain.Symbol())
					}
				}
			}
		}
	}
	return fmt.Errorf("%w: %s is not legal during %s", ErrIllegalAction, action.ID(), g.Phase)
}
