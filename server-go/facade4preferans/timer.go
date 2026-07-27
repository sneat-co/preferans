// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

var errStaleTurnTimeout = errors.New("preferans: stale turn timeout")

func (s *Service) armTurnTimer(ctx context.Context, gameID string) error {
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	turn := timerTurnIdentityFor(record)
	shouldArm := record.Started &&
		effectiveLifecycle(record) == LifecycleActive &&
		record.MoveTimeout > 0 &&
		!record.Engine.IsFinished() &&
		record.Engine.Current >= 0 &&
		record.Engine.Current < len(record.Players) &&
		record.Players[record.Engine.Current].IsHuman()
	if !shouldArm {
		if record.TurnDeadline.IsZero() {
			return nil
		}
		for {
			expectedRevision := record.Revision
			_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
				if !turn.matches(*current) {
					return errStaleTurnTimeout
				}
				if current.Revision != expectedRevision {
					return ErrConcurrentUpdate
				}
				current.TurnNonce++
				current.TurnDeadline = time.Time{}
				current.UpdatedAt = s.Now().UTC()
				return nil
			})
			switch {
			case err == nil, errors.Is(err, errStaleTurnTimeout):
				return nil
			case !errors.Is(err, ErrConcurrentUpdate):
				return err
			}
			record, err = s.reloadSameTimerTurn(ctx, gameID, turn)
			if errors.Is(err, errStaleTurnTimeout) {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
	if s.Scheduler == nil {
		return ErrTimerUnavailable
	}
	// Another arming call already owns this exact turn. Do not extend its
	// deadline or create a second scheduled delivery.
	if !record.TurnDeadline.IsZero() {
		return nil
	}

	dueAt := s.Now().UTC().Add(time.Duration(record.MoveTimeout) * time.Second)
	var armed GameRecord
	for {
		expectedRevision := record.Revision
		armed, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			if !turn.matches(*current) {
				return errStaleTurnTimeout
			}
			if current.Revision != expectedRevision {
				return ErrConcurrentUpdate
			}
			current.TurnNonce++
			current.TurnDeadline = dueAt
			current.UpdatedAt = s.Now().UTC()
			return nil
		})
		switch {
		case err == nil:
			// Continue below and schedule the successfully persisted deadline.
		case errors.Is(err, errStaleTurnTimeout):
			return nil
		case errors.Is(err, ErrConcurrentUpdate):
			record, err = s.reloadSameTimerTurn(ctx, gameID, turn)
			if errors.Is(err, errStaleTurnTimeout) {
				return nil
			}
			if err != nil {
				return err
			}
			continue
		default:
			return err
		}
		break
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
	if err := s.expireActiveGameIfDue(ctx, gameID); err != nil {
		return err
	}
	var deliveredTurn timerTurnIdentity
	haveDeliveredTurn := false
	for {
		record, err := s.Store.Get(ctx, gameID)
		if err != nil {
			return err
		}
		if effectiveLifecycle(record) != LifecycleActive ||
			record.Engine.IsFinished() {
			return nil
		}
		if record.TurnNonce != turnNonce {
			// A retry of a delivery that already committed its action must
			// never replay it. If its post-commit continuation was interrupted,
			// the cleared deadline or robot turn identifies safe resume work.
			seat := record.Engine.Current
			if record.TurnDeadline.IsZero() ||
				(seat >= 0 && seat < len(record.Players) &&
					!record.Players[seat].IsHuman()) {
				return s.ResumeGame(ctx, gameID)
			}
			return nil
		}
		if record.TurnDeadline.IsZero() {
			return s.ResumeGame(ctx, gameID)
		}
		if s.Now().UTC().Before(record.TurnDeadline) {
			if s.Scheduler == nil {
				return ErrTimerUnavailable
			}
			if err = s.Scheduler.ScheduleTurnTimeout(
				ctx,
				gameID,
				record.TurnNonce,
				record.TurnDeadline,
			); err != nil {
				return fmt.Errorf("reschedule early preferans turn timeout: %w", err)
			}
			return nil
		}
		seat := record.Engine.Current
		if seat < 0 || seat >= len(record.Players) || !record.Players[seat].IsHuman() {
			return nil
		}

		turn := timerTurnIdentityFor(record)
		if !haveDeliveredTurn {
			deliveredTurn = turn
			haveDeliveredTurn = true
		} else if !deliveredTurn.matches(record) {
			// A retry may cross a genuine turn transition whose revision also
			// changed. The old delivery must never act on that new turn.
			return nil
		}
		action, err := s.awolAction(record, seat)
		if err != nil {
			return err
		}
		expectedRevision := record.Revision
		_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			if !deliveredTurn.matches(*current) {
				return errStaleTurnTimeout
			}
			if current.Revision != expectedRevision {
				return ErrConcurrentUpdate
			}
			if current.TurnDeadline.IsZero() ||
				s.Now().UTC().Before(current.TurnDeadline) {
				return errStaleTurnTimeout
			}
			if err := current.Engine.Apply(seat, action); err != nil {
				return err
			}
			current.TurnNonce++
			current.TurnDeadline = time.Time{}
			current.LastAutoMoveData = &AutoMoveNotice{
				PlayerName: current.Players[seat].Name,
				Action:     action,
			}
			current.LastAutoMove = fmt.Sprintf(
				"⏱ %s timed out — %s was played automatically.",
				current.Players[seat].Name,
				action.Label(),
			)
			current.LastAIWarning = ""
			current.LastAIWarningData = nil
			now := s.Now().UTC()
			refreshActiveGameExpiry(current, now)
			current.UpdatedAt = now
			return nil
		})
		switch {
		case err == nil:
			if err = s.ResumeGame(ctx, gameID); err != nil {
				return fmt.Errorf(
					"%w: resume committed timeout action: %w",
					ErrProgressPending,
					err,
				)
			}
			return nil
		case errors.Is(err, errStaleTurnTimeout):
			return nil
		case errors.Is(err, ErrConcurrentUpdate):
			if err = ctx.Err(); err != nil {
				return err
			}
			// Re-read and recompute the legal fallback. Presentation-only
			// writes preserve the identity; real play changes it and exits as
			// an idempotent stale delivery on the next iteration.
			continue
		default:
			return err
		}
	}
}

type timerTurnIdentity struct {
	nonce       int64
	deadline    time.Time
	deal        int
	phase       preferans.Phase
	current     int
	currentHand int
}

func timerTurnIdentityFor(record GameRecord) timerTurnIdentity {
	return timerTurnIdentity{
		nonce:       record.TurnNonce,
		deadline:    record.TurnDeadline,
		deal:        record.Engine.Deal,
		phase:       record.Engine.Phase,
		current:     record.Engine.Current,
		currentHand: record.Engine.CurrentHand,
	}
}

func (turn timerTurnIdentity) matches(record GameRecord) bool {
	return record.TurnNonce == turn.nonce &&
		record.TurnDeadline.Equal(turn.deadline) &&
		record.Engine.Deal == turn.deal &&
		record.Engine.Phase == turn.phase &&
		record.Engine.Current == turn.current &&
		record.Engine.CurrentHand == turn.currentHand
}

func (s *Service) reloadSameTimerTurn(
	ctx context.Context,
	gameID string,
	turn timerTurnIdentity,
) (GameRecord, error) {
	if err := ctx.Err(); err != nil {
		return GameRecord{}, err
	}
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return GameRecord{}, err
	}
	if !turn.matches(record) {
		return GameRecord{}, errStaleTurnTimeout
	}
	return record, nil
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
