// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	DefaultLobbyLifetime      = 24 * time.Hour
	ReservedLobbyLifetime     = 15 * time.Minute
	DefaultActiveGameLifetime = 7 * 24 * time.Hour
)

var errStaleActiveGameExpiry = errors.New("preferans: stale active-game expiry")

func effectiveLifecycle(game GameRecord) GameLifecycle {
	if game.Lifecycle != "" {
		return game.Lifecycle
	}
	switch {
	case game.Started && game.Engine.IsFinished():
		return LifecycleFinished
	case game.Started:
		return LifecycleActive
	default:
		return LifecycleLobby
	}
}

func effectiveReservationStatus(game GameRecord) ReservationStatus {
	if game.ReservationStatus != "" {
		return game.ReservationStatus
	}
	switch {
	case game.StakeCoins > 0:
		return ReservationReserved
	case anyStakeReserved(game.StakeReserved), anyStakeAttempted(game.StakeAttempted):
		return ReservationReserving
	default:
		return ReservationOpen
	}
}

func effectiveSettlementStatus(game GameRecord) SettlementStatus {
	if game.SettlementStatus != "" {
		return game.SettlementStatus
	}
	if game.Settled {
		return SettlementSettled
	}
	return SettlementNone
}

func (s *Service) scheduleLobbyExpiry(ctx context.Context, game GameRecord) error {
	if s.LobbyScheduler == nil || game.LobbyExpiresAt.IsZero() {
		return nil
	}
	if err := s.LobbyScheduler.ScheduleLobbyExpiry(ctx, game.ID, game.LobbyExpiresAt); err != nil {
		s.setReservationError(ctx, game.ID, fmt.Sprintf("automatic lobby expiry scheduling failed: %v", err))
		return err
	}
	return nil
}

func refreshActiveGameExpiry(game *GameRecord, now time.Time) {
	game.ActiveExpiryNonce++
	game.ActiveExpiresAt = now.Add(DefaultActiveGameLifetime)
}

func (s *Service) scheduleCurrentActiveGameExpiry(ctx context.Context, gameID string) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	return s.scheduleActiveGameExpiry(ctx, game)
}

func (s *Service) scheduleActiveGameExpiry(ctx context.Context, game GameRecord) error {
	if effectiveLifecycle(game) != LifecycleActive ||
		game.Engine.IsFinished() ||
		game.ActiveExpiresAt.IsZero() ||
		s.ActiveScheduler == nil {
		return nil
	}
	return s.ActiveScheduler.ScheduleActiveGameExpiry(
		ctx,
		game.ID,
		game.ActiveExpiryNonce,
		game.ActiveExpiresAt,
	)
}

// RunLobbyExpiry is the stale-safe worker target for automatic lobby expiry.
// Early or stale delivery repairs the current lease; a due current lease expires.
func (s *Service) RunLobbyExpiry(
	ctx context.Context,
	gameID string,
	_ time.Time,
) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if effectiveLifecycle(game) == LifecycleActive {
		return s.scheduleActiveGameExpiry(ctx, game)
	}
	if effectiveLifecycle(game) == LifecycleExpired {
		return s.RetryRefund(ctx, gameID)
	}
	if game.Started ||
		effectiveLifecycle(game) != LifecycleLobby ||
		game.LobbyExpiresAt.IsZero() {
		return nil
	}
	if s.Now().UTC().Before(game.LobbyExpiresAt) {
		// Early and stale deliveries must leave a current durable delivery
		// behind. This also repairs a failed enqueue when the reservation saga
		// shortened the original lobby lease.
		return s.scheduleLobbyExpiry(ctx, game)
	}
	// Once the current lease is due, expire it even if this delivery carried an
	// older deadline. The current persisted deadline is authoritative.
	return s.expireGame(ctx, game)
}

// RunActiveGameExpiry closes an unfinished game only when both the durable
// inactivity nonce and deadline still match the delivered task. A stale or
// early delivery repairs scheduling for the newest lease and performs no move.
func (s *Service) RunActiveGameExpiry(
	ctx context.Context,
	gameID string,
	expectedNonce int64,
	expectedExpiry time.Time,
) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if effectiveLifecycle(game) == LifecycleExpired &&
		game.CloseReason == CloseReasonGameInactivity {
		return s.RetryRefund(ctx, gameID)
	}
	if effectiveLifecycle(game) != LifecycleActive || game.Engine.IsFinished() {
		return nil
	}
	if game.ActiveExpiryNonce != expectedNonce ||
		!game.ActiveExpiresAt.Equal(expectedExpiry) ||
		s.Now().UTC().Before(game.ActiveExpiresAt) {
		return s.scheduleActiveGameExpiry(ctx, game)
	}
	return s.expireActiveGame(ctx, game)
}

func (s *Service) expireActiveGameIfDue(ctx context.Context, gameID string) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if effectiveLifecycle(game) == LifecycleExpired &&
		game.CloseReason == CloseReasonGameInactivity {
		return s.RetryRefund(ctx, gameID)
	}
	if effectiveLifecycle(game) != LifecycleActive ||
		game.Engine.IsFinished() ||
		game.ActiveExpiresAt.IsZero() ||
		s.Now().UTC().Before(game.ActiveExpiresAt) {
		return nil
	}
	return s.expireActiveGame(ctx, game)
}

func (s *Service) expireActiveGame(ctx context.Context, expected GameRecord) error {
	_, err := s.Store.Update(ctx, expected.ID, func(game *GameRecord) error {
		if effectiveLifecycle(*game) != LifecycleActive ||
			game.Engine.IsFinished() ||
			game.ActiveExpiryNonce != expected.ActiveExpiryNonce ||
			!game.ActiveExpiresAt.Equal(expected.ActiveExpiresAt) ||
			game.ActiveExpiresAt.IsZero() ||
			s.Now().UTC().Before(game.ActiveExpiresAt) {
			return errStaleActiveGameExpiry
		}
		now := s.Now().UTC()
		game.Lifecycle = LifecycleExpired
		game.CloseReason = CloseReasonGameInactivity
		game.ClosedAt = now
		game.ActiveExpiresAt = time.Time{}
		game.TurnNonce++
		game.TurnDeadline = time.Time{}
		if anyStakeAttempted(game.StakeAttempted) || anyStakeReserved(game.StakeReserved) {
			game.ReservationStatus = ReservationRefunding
		} else {
			game.ReservationStatus = ReservationRefunded
		}
		game.UpdatedAt = now
		return nil
	})
	if errors.Is(err, errStaleActiveGameExpiry) {
		latest, getErr := s.Store.Get(ctx, expected.ID)
		if getErr != nil {
			return getErr
		}
		return s.scheduleActiveGameExpiry(ctx, latest)
	}
	if err != nil {
		return err
	}
	return s.RetryRefund(ctx, expected.ID)
}

func (s *Service) expireLobbyIfDue(ctx context.Context, gameID string) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if effectiveLifecycle(game) == LifecycleExpired {
		return s.RetryRefund(ctx, gameID)
	}
	if game.Started ||
		effectiveLifecycle(game) != LifecycleLobby ||
		game.LobbyExpiresAt.IsZero() ||
		s.Now().UTC().Before(game.LobbyExpiresAt) {
		return nil
	}
	return s.expireGame(ctx, game)
}

func (s *Service) expireGame(ctx context.Context, game GameRecord) error {
	if _, err := s.closeLobby(ctx, game.ID, "", LifecycleExpired, CloseReasonLobbyExpired); err != nil {
		return err
	}
	return s.RetryRefund(ctx, game.ID)
}

// CancelGame closes a not-yet-started table and compensates every durable
// reservation attempt. Repeating it is safe and resumes an interrupted refund.
func (s *Service) CancelGame(
	ctx context.Context,
	gameID, hostUserID string,
) (View, error) {
	game, err := s.closeLobby(
		ctx,
		gameID,
		hostUserID,
		LifecycleCancelled,
		CloseReasonHostCancelled,
	)
	if err != nil {
		return View{}, err
	}
	refundErr := s.RetryRefund(ctx, gameID)
	latest, getErr := s.Store.Get(ctx, gameID)
	if getErr != nil {
		return View{}, getErr
	}
	view, viewErr := viewFor(latest, hostUserID)
	if viewErr != nil {
		return View{}, viewErr
	}
	if refundErr != nil {
		return view, refundErr
	}
	_ = game
	return view, nil
}

func (s *Service) closeLobby(
	ctx context.Context,
	gameID, hostUserID string,
	lifecycle GameLifecycle,
	reason CloseReason,
) (GameRecord, error) {
	return s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if hostUserID != "" && game.HostUserID != hostUserID {
			return ErrNotHost
		}
		if game.Started {
			return ErrNotInLobby
		}
		currentLifecycle := effectiveLifecycle(*game)
		if currentLifecycle == LifecycleCancelled || currentLifecycle == LifecycleExpired {
			return nil
		}
		if currentLifecycle != LifecycleLobby {
			return ErrGameClosed
		}
		game.Lifecycle = lifecycle
		game.CloseReason = reason
		game.ClosedAt = s.Now().UTC()
		game.LobbyExpiresAt = time.Time{}
		if anyStakeAttempted(game.StakeAttempted) || anyStakeReserved(game.StakeReserved) {
			game.ReservationStatus = ReservationRefunding
		} else {
			game.ReservationStatus = ReservationRefunded
		}
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
}

// RetryRefund resumes compensation after cancellation/expiry. For an
// ambiguous reservation attempt it first retries the idempotent debit, then
// refunds it, ensuring the final net effect is zero.
func (s *Service) RetryRefund(ctx context.Context, gameID string) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	lifecycle := effectiveLifecycle(game)
	if lifecycle != LifecycleCancelled && lifecycle != LifecycleExpired {
		return ErrGameClosed
	}
	if effectiveReservationStatus(game) == ReservationRefunded {
		return nil
	}
	stake := game.IntendedStakeCoins
	if stake <= 0 {
		stake = game.StakeCoins
	}
	if stake <= 0 {
		_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			current.ReservationStatus = ReservationRefunded
			current.ReservationError = ""
			current.UpdatedAt = s.Now().UTC()
			return nil
		})
		return err
	}
	if s.Wallet == nil {
		return errors.New("preferans: coin wallet is not configured")
	}

	for seat, player := range game.Players {
		if !player.IsHuman() || (!game.StakeAttempted[seat] && !game.StakeReserved[seat]) {
			continue
		}
		if !game.StakeReserved[seat] {
			if err = s.Wallet.Stake(
				ctx,
				player.UserID,
				stake,
				reservationKey(game.ID, player.UserID),
			); err != nil {
				s.setReservationError(ctx, gameID, fmt.Sprintf("resolve %s reservation before refund: %v", player.Name, err))
				return fmt.Errorf("resolve %s reservation before refund: %w", player.Name, err)
			}
			game, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
				if seat >= len(current.Players) || current.Players[seat].UserID != player.UserID {
					return ErrConcurrentUpdate
				}
				current.StakeReserved[seat] = true
				current.UpdatedAt = s.Now().UTC()
				return nil
			})
			if err != nil {
				return err
			}
		}
		if game.StakeRefunded[seat] {
			continue
		}
		if err = s.Wallet.Award(
			ctx,
			player.UserID,
			stake,
			refundKey(game.ID, player.UserID),
		); err != nil {
			s.setReservationError(ctx, gameID, fmt.Sprintf("refund %s: %v", player.Name, err))
			return fmt.Errorf("refund %s: %w", player.Name, err)
		}
		game, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			if seat >= len(current.Players) || current.Players[seat].UserID != player.UserID {
				return ErrConcurrentUpdate
			}
			current.StakeRefunded[seat] = true
			current.UpdatedAt = s.Now().UTC()
			return nil
		})
		if err != nil {
			return err
		}
	}

	_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
		for seat, player := range current.Players {
			if player.IsHuman() &&
				(current.StakeAttempted[seat] || current.StakeReserved[seat]) &&
				!current.StakeRefunded[seat] {
				return ErrConcurrentUpdate
			}
		}
		current.ReservationStatus = ReservationRefunded
		current.ReservationError = ""
		current.UpdatedAt = s.Now().UTC()
		return nil
	})
	return err
}

func (s *Service) setReservationError(ctx context.Context, gameID, message string) {
	_, _ = s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		lifecycle := effectiveLifecycle(*game)
		if lifecycle == LifecycleActive ||
			lifecycle == LifecycleFinished ||
			((lifecycle == LifecycleCancelled || lifecycle == LifecycleExpired) &&
				effectiveReservationStatus(*game) == ReservationRefunded) {
			return nil
		}
		game.ReservationError = message
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
}

func anyStakeAttempted(attempted [3]bool) bool {
	return attempted[0] || attempted[1] || attempted[2]
}

func refundKey(gameID, userID string) string {
	return "preferans:" + gameID + ":refund:" + userID
}
