// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sneat-games/preferans/server-go/preferans"
)

var errStaleTurnTimeout = errors.New("preferans: stale turn timeout")

func (s *Service) armTurnTimer(ctx context.Context, gameID string) error {
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	shouldArm := record.Started &&
		record.MoveTimeout > 0 &&
		!record.Engine.IsFinished() &&
		record.Engine.Current >= 0 &&
		record.Engine.Current < len(record.Players) &&
		record.Players[record.Engine.Current].IsHuman()
	if !shouldArm {
		if record.TurnDeadline.IsZero() {
			return nil
		}
		_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			current.TurnNonce++
			current.TurnDeadline = time.Time{}
			current.UpdatedAt = s.Now().UTC()
			return nil
		})
		return err
	}
	if s.Scheduler == nil {
		return ErrTimerUnavailable
	}

	expectedRevision := record.Revision
	dueAt := s.Now().UTC().Add(time.Duration(record.MoveTimeout) * time.Second)
	armed, err := s.Store.Update(ctx, gameID, func(current *GameRecord) error {
		if current.Revision != expectedRevision || current.Engine.Current != record.Engine.Current {
			return ErrConcurrentUpdate
		}
		current.TurnNonce++
		current.TurnDeadline = dueAt
		current.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return err
	}
	if err = s.Scheduler.ScheduleTurnTimeout(ctx, gameID, armed.TurnNonce, dueAt); err != nil {
		_, _ = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			if current.TurnNonce == armed.TurnNonce {
				current.TurnNonce++
				current.TurnDeadline = time.Time{}
			}
			return nil
		})
		return fmt.Errorf("schedule preferans turn timeout: %w", err)
	}
	return nil
}

// RunTurnTimeout applies the configured legal fallback for the still-current
// human turn. A stale or early delivery is an idempotent no-op.
func (s *Service) RunTurnTimeout(ctx context.Context, gameID string, turnNonce int64) error {
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if record.TurnNonce != turnNonce ||
		record.TurnDeadline.IsZero() ||
		s.Now().UTC().Before(record.TurnDeadline) ||
		record.Engine.IsFinished() {
		return nil
	}
	seat := record.Engine.Current
	if seat < 0 || seat >= len(record.Players) || !record.Players[seat].IsHuman() {
		return nil
	}

	action, err := s.awolAction(record, seat)
	if err != nil {
		return err
	}
	expectedRevision := record.Revision
	_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
		if current.Revision != expectedRevision ||
			current.TurnNonce != turnNonce ||
			current.Engine.Current != seat ||
			current.TurnDeadline.IsZero() ||
			s.Now().UTC().Before(current.TurnDeadline) {
			return errStaleTurnTimeout
		}
		if err := current.Engine.Apply(seat, action); err != nil {
			return err
		}
		current.TurnNonce++
		current.TurnDeadline = time.Time{}
		current.LastAutoMove = fmt.Sprintf(
			"⏱ %s timed out — %s was played automatically.",
			current.Players[seat].Name,
			action.Label(),
		)
		current.UpdatedAt = s.Now().UTC()
		return nil
	})
	if errors.Is(err, errStaleTurnTimeout) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = s.advanceRobots(ctx, gameID); err != nil {
		return err
	}
	return s.armTurnTimer(ctx, gameID)
}

func (s *Service) awolAction(record GameRecord, seat int) (preferans.Action, error) {
	strategy := record.AWOLStrategy
	if strategy == "" || strategy == AWOLRandom {
		return s.randomLegalAction(record.Engine, seat)
	}
	if strategy != AWOLWorst {
		return preferans.Action{}, ErrInvalidTimer
	}
	return conservativeAWOLAction(record.Engine, seat)
}

// conservativeAWOLAction is a transparent deterministic safety heuristic.
// The legacy setting name is "worst", but a timeout must never intentionally
// multiply a player's monetary liability by jumping to the highest contract or
// volunteering an unsafe whist.
func conservativeAWOLAction(game preferans.Game, seat int) (preferans.Action, error) {
	legal := game.LegalActions(seat)
	if len(legal) == 0 {
		return preferans.Action{}, fmt.Errorf("preferans: seat %d has no legal AWOL action", seat)
	}
	switch game.Phase {
	case preferans.PhaseBidding:
		return legal[0], nil // Pass.
	case preferans.PhaseDeclaring:
		return legal[0], nil // Lowest contract already won in the auction.
	case preferans.PhaseWhisting:
		return legal[0], nil // Do not volunteer a new scoring obligation.
	case preferans.PhaseWhistMode:
		return preferans.Action{Type: preferans.ActionOpenWhist}, nil
	case preferans.PhaseDiscarding:
		return lowestCardAction(legal), nil
	case preferans.PhasePlaying:
		playingHand := game.PlayingHand()
		if game.Contract.Kind == preferans.ContractAllPass ||
			(game.Contract.Kind == preferans.ContractMisere && playingHand == game.Declarer) {
			return lowestCardAction(legal), nil
		}
		// On a normal contract this protects the current side's obligation:
		// declarer seeks tricks and defenders seek the required whist tricks.
		return highestCardAction(legal), nil
	default:
		return legal[0], nil
	}
}

func highestCardAction(actions []preferans.Action) preferans.Action {
	best := actions[0]
	for _, action := range actions[1:] {
		if action.Card.Rank > best.Card.Rank {
			best = action
		}
	}
	return best
}

func lowestCardAction(actions []preferans.Action) preferans.Action {
	best := actions[0]
	for _, action := range actions[1:] {
		if action.Card.Rank < best.Card.Rank {
			best = action
		}
	}
	return best
}
