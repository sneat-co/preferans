// Copyright 2026 Sneat.app

package preferans

import "fmt"

func (g *Game) Apply(seat int, action Action) error {
	if err := g.ValidateAction(seat, action); err != nil {
		return err
	}
	switch g.Phase {
	case PhaseBidding:
		return g.applyAuction(seat, action)
	case PhaseDiscarding:
		return g.applyDiscard(seat, action.Card)
	case PhaseDeclaring:
		g.Contract = action.Contract
		g.startWhisting()
		return nil
	case PhaseWhisting:
		return g.applyWhist(seat, action)
	case PhaseWhistMode:
		return g.applyWhistMode(seat, action)
	case PhasePlaying:
		return g.applyCard(seat, action.Card)
	default:
		return fmt.Errorf("%w: unsupported phase %s", ErrInvalidState, g.Phase)
	}
}

func (g *Game) applyAuction(seat int, action Action) error {
	g.Auction.Called[seat] = true
	g.Auction.History = append(g.Auction.History, AuctionCall{Seat: seat, Action: action})
	if action.Type == ActionPass {
		g.Auction.Passed[seat] = true
	} else {
		g.Auction.Highest = action.Contract
		g.Auction.HighestBidder = seat
	}

	if (!g.Auction.Highest.Valid() && g.passedCount() == PlayerCount) ||
		(g.Auction.Highest.Valid() && g.passedCount() == PlayerCount-1) {
		if !g.Auction.Highest.Valid() {
			g.Contract = AllPass
			g.Declarer = -1
			g.startPlay()
			return nil
		}
		g.Declarer = g.Auction.HighestBidder
		g.Hands[g.Declarer] = append(g.Hands[g.Declarer], g.Talon...)
		SortHand(g.Hands[g.Declarer])
		g.Phase = PhaseDiscarding
		g.Current = g.Declarer
		g.CurrentHand = g.Declarer
		return nil
	}
	g.Current = g.nextAuctionSeat(seat)
	g.CurrentHand = g.Current
	return nil
}

func (g *Game) applyDiscard(seat int, card Card) error {
	hand, ok := removeCard(g.Hands[seat], card)
	if !ok {
		return fmt.Errorf("%w: card %s is not in hand", ErrIllegalAction, card.Code())
	}
	g.Hands[seat] = hand
	g.Discard = append(g.Discard, card)
	if len(g.Discard) < 2 {
		return nil
	}
	if g.Auction.Highest.Kind == ContractMisere {
		g.Contract = Misere
		g.startMiserePlay()
		return nil
	}
	g.Phase = PhaseDeclaring
	g.Current = g.Declarer
	g.CurrentHand = g.Declarer
	return nil
}

func (g *Game) startWhisting() {
	g.Phase = PhaseWhisting
	g.Current = nextSeat(g.Declarer)
	g.CurrentHand = g.Current
}

func (g *Game) applyWhist(seat int, action Action) error {
	if g.HalfWhistOfferedBy >= 0 {
		halfWhister := g.HalfWhistOfferedBy
		g.HalfWhistOfferedBy = -1
		if action.Type == ActionPass {
			g.HalfWhister = halfWhister
			g.Whists[seat] = WhistPass
			g.Whists[halfWhister] = WhistPass
			return g.finishMadeDealWithoutPlay(DealEndHalfWhistAccepted)
		}
		g.Whists[seat] = WhistPlay
		g.Whists[halfWhister] = WhistPass
		return g.startWhistModeChoice(seat)
	}

	if action.Type == ActionHalfWhist {
		g.HalfWhistOfferedBy = seat
		g.Current = nextSeat(g.Declarer)
		g.CurrentHand = g.Current
		return nil
	}
	if action.Type == ActionWhist {
		g.Whists[seat] = WhistPlay
	} else {
		g.Whists[seat] = WhistPass
	}
	for _, defender := range g.defenders() {
		if g.Whists[defender] == WhistUndecided {
			g.Current = defender
			return nil
		}
	}
	if g.whistCount() == 0 && g.Contract.Level < 10 {
		return g.finishMadeDealWithoutPlay(DealEndDefendersPassed)
	}
	if g.whistCount() == 1 {
		whister := g.defenders()[0]
		if g.Whists[whister] != WhistPlay {
			whister = g.defenders()[1]
		}
		return g.startWhistModeChoice(whister)
	}
	g.WhistMode = WhistModeClosed
	g.startPlay()
	return nil
}

func (g *Game) startWhistModeChoice(whister int) error {
	if whister < 0 || whister >= PlayerCount || g.Whists[whister] != WhistPlay {
		return fmt.Errorf("%w: invalid whist controller %d", ErrInvalidState, whister)
	}
	g.Phase = PhaseWhistMode
	g.Current = whister
	g.CurrentHand = whister
	return nil
}

func (g *Game) applyWhistMode(seat int, action Action) error {
	g.DefenseController = -1
	g.OpenHands = [3]bool{}
	g.MisereDefensePending = false
	switch action.Type {
	case ActionOpenWhist:
		g.WhistMode = WhistModeOpen
		g.DefenseController = seat
		for _, defender := range g.defenders() {
			g.OpenHands[defender] = true
		}
	case ActionClosedWhist:
		g.WhistMode = WhistModeClosed
	default:
		return fmt.Errorf("%w: unsupported whist mode %s", ErrIllegalAction, action.Type)
	}
	g.startPlay()
	return nil
}

func (g *Game) startMiserePlay() {
	g.WhistMode = WhistModeOpen
	g.DefenseController = -1
	g.OpenHands = [3]bool{}
	g.MisereDefensePending = g.Declarer == g.Forehand
	if !g.MisereDefensePending {
		g.openDefenderHands()
	}
	g.startPlay()
}

func (g *Game) openDefenderHands() {
	for _, defender := range g.defenders() {
		g.OpenHands[defender] = true
	}
}

func (g *Game) startPlay() {
	g.Phase = PhasePlaying
	g.Leader = g.Forehand
	g.CurrentTrick = nil
	g.TrickNumber = 0
	g.setPlayTurn(g.Forehand)
}

func (g *Game) setPlayTurn(handSeat int) {
	g.CurrentHand = handSeat
	g.Current = handSeat
	if g.WhistMode == WhistModeOpen &&
		g.DefenseController >= 0 &&
		handSeat != g.Declarer {
		g.Current = g.DefenseController
	}
}

func (g *Game) applyCard(_ int, card Card) error {
	handSeat := g.CurrentHand
	hand, ok := removeCard(g.Hands[handSeat], card)
	if !ok {
		return fmt.Errorf("%w: card %s is not in hand", ErrIllegalAction, card.Code())
	}
	g.Hands[handSeat] = hand
	g.CurrentTrick = append(g.CurrentTrick, PlayedCard{Seat: handSeat, Card: card})
	if g.MisereDefensePending &&
		g.Contract.Kind == ContractMisere &&
		handSeat == g.Declarer &&
		len(g.CurrentTrick) == 1 {
		// Standard open-defense timing: a forehand declarer leads without
		// seeing the defenders' hands. They become open immediately after
		// that lead, before the next player acts.
		g.openDefenderHands()
		g.MisereDefensePending = false
	}
	if len(g.CurrentTrick) < PlayerCount {
		g.setPlayTurn(nextSeat(handSeat))
		return nil
	}

	winner := g.trickWinner()
	g.Tricks[winner]++
	g.LastTrick = append(g.LastTrick[:0], g.CurrentTrick...)
	g.CurrentTrick = nil
	g.TrickNumber++
	if g.TrickNumber == 10 {
		return g.finishDeal(DealEndAllTricksPlayed)
	}

	if g.Contract.Kind == ContractAllPass && g.TrickNumber < 3 {
		g.Leader = g.Forehand
	} else {
		g.Leader = winner
	}
	g.setPlayTurn(g.Leader)
	return nil
}

func (g Game) trickWinner() int {
	required, forced := g.requiredSuit()
	if !forced {
		required = g.CurrentTrick[0].Card.Suit
	}
	hasRequired := false
	for _, play := range g.CurrentTrick {
		if play.Card.Suit == required {
			hasRequired = true
			break
		}
	}
	if !hasRequired {
		required = g.CurrentTrick[0].Card.Suit
	}

	best := g.CurrentTrick[0]
	for _, play := range g.CurrentTrick[1:] {
		if beats(play.Card, best.Card, required, g.Contract) {
			best = play
		}
	}
	return best.Seat
}

func beats(candidate, incumbent Card, lead Suit, contract Contract) bool {
	if contract.Kind == ContractGame && contract.Strain != NoTrump {
		candidateTrump := candidate.Suit == contract.Strain
		incumbentTrump := incumbent.Suit == contract.Strain
		if candidateTrump != incumbentTrump {
			return candidateTrump
		}
	}
	if candidate.Suit != incumbent.Suit {
		return candidate.Suit == lead && incumbent.Suit != lead
	}
	return candidate.Rank > incumbent.Rank
}
