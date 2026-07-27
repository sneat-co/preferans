// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"fmt"

	"github.com/sneat-co/preferans/server-go/preferans"
)

// ResumeGame completes the retryable work that follows an already-committed
// engine transition. It never replays a human or timeout action. Robot
// advancement is bounded, and settlement, expiry scheduling, and turn-timer
// arming are each idempotent, so a host may safely retry this method after any
// error or delayed-task redelivery.
func (s *Service) ResumeGame(ctx context.Context, gameID string) error {
	if err := s.expireActiveGameIfDue(ctx, gameID); err != nil {
		return fmt.Errorf("check active-game expiry: %w", err)
	}
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if !record.Started {
		return nil
	}
	switch effectiveLifecycle(record) {
	case LifecycleActive:
		// Continue below.
	case LifecycleExpired:
		if record.CloseReason == CloseReasonGameInactivity {
			return s.RetryRefund(ctx, gameID)
		}
		return nil
	case LifecycleFinished:
		if record.Engine.IsFinished() && !record.Settled {
			return s.RetrySettlement(ctx, gameID)
		}
		return nil
	case LifecycleCancelled:
		return nil
	default:
		return nil
	}

	if err = s.advanceRobots(ctx, gameID); err != nil {
		return fmt.Errorf("advance preferans robots: %w", err)
	}
	record, err = s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if effectiveLifecycle(record) != LifecycleActive {
		return nil
	}
	if record.Engine.Phase == preferans.PhaseFinished {
		// advanceRobots normally settles this before returning, but retaining
		// the explicit guard makes recovery safe across older persisted state.
		return s.RetrySettlement(ctx, gameID)
	}
	if err = s.scheduleActiveGameExpiry(ctx, record); err != nil {
		return fmt.Errorf("schedule active-game expiry: %w", err)
	}
	if err = s.armTurnTimer(ctx, gameID); err != nil {
		return fmt.Errorf("arm preferans turn timer: %w", err)
	}
	return nil
}
