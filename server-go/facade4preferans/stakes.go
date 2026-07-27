// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"fmt"

	"github.com/sneat-co/preferans/server-go/preferans"
)

func (s *Service) SetPlayerStake(
	ctx context.Context,
	gameID, userID string,
	maxStakeCoins int,
) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	if maxStakeCoins <= 0 {
		return View{}, ErrInvalidStake
	}
	if s.Wallet == nil {
		return View{}, errors.New("preferans: coin wallet is not configured")
	}
	balance, err := s.Wallet.Balance(ctx, userID)
	if err != nil {
		return View{}, fmt.Errorf("read game coin balance: %w", err)
	}
	if balance < maxStakeCoins {
		return View{}, fmt.Errorf("%w: offered %d coins but only %d are available",
			ErrInvalidStake, maxStakeCoins, balance)
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if effectiveLifecycle(*game) != LifecycleLobby {
			return ErrGameClosed
		}
		if game.Started {
			return ErrNotInLobby
		}
		if effectiveReservationStatus(*game) != ReservationOpen {
			return ErrStakeLocked
		}
		seat := playerSeat(game.Players, userID)
		if seat < 0 || !game.Players[seat].IsHuman() {
			return ErrPlayerNotFound
		}
		if game.Players[seat].Ready {
			return ErrStakeLocked
		}
		game.Players[seat].MaxStakeCoins = maxStakeCoins
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, userID)
}

func (s *Service) SetReady(
	ctx context.Context,
	gameID, userID string,
	ready bool,
) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if game.Started {
			if ready {
				return nil
			}
			return ErrNotInLobby
		}
		if effectiveLifecycle(*game) != LifecycleLobby {
			return ErrGameClosed
		}
		if len(game.Players) != preferans.PlayerCount {
			return ErrNeedThreePlayers
		}
		seat := playerSeat(game.Players, userID)
		if seat < 0 || !game.Players[seat].IsHuman() {
			return ErrPlayerNotFound
		}
		reservationStatus := effectiveReservationStatus(*game)
		if reservationStatus != ReservationOpen {
			if ready && game.Players[seat].Ready &&
				(reservationStatus == ReservationReserving || reservationStatus == ReservationReserved) {
				return nil
			}
			return ErrStakeLocked
		}
		if ready && (game.Players[seat].ChatID == 0 || game.Players[seat].MessageID == 0) {
			return ErrPlayerNotReady
		}
		game.Players[seat].Ready = ready
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	if !ready || !allPlayersReady(record) {
		return viewFor(record, userID)
	}
	if err = s.RetryReservation(ctx, gameID); err != nil {
		return View{}, err
	}
	return s.GetView(ctx, gameID, userID)
}

// RetryReservation resumes the durable reservation saga and auto-starts as
// soon as every human debit is recorded.
func (s *Service) RetryReservation(ctx context.Context, gameID string) error {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return err
	}
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	record, err = s.reserveAgreedStake(ctx, record)
	if err != nil {
		return err
	}
	if effectiveReservationStatus(record) == ReservationReserved {
		if err = s.startReservedGame(ctx, gameID); err != nil {
			s.setReservationError(ctx, gameID, fmt.Sprintf("reserved; automatic start pending: %v", err))
			return err
		}
	}
	return nil
}

func (s *Service) reserveAgreedStake(ctx context.Context, snapshot GameRecord) (GameRecord, error) {
	if snapshot.Started {
		return snapshot, nil
	}
	if effectiveLifecycle(snapshot) != LifecycleLobby {
		return snapshot, ErrGameClosed
	}
	if !allPlayersReady(snapshot) {
		return snapshot, ErrPlayerNotReady
	}
	if s.Wallet == nil {
		return snapshot, errors.New("preferans: coin wallet is not configured")
	}

	current := snapshot
	var err error
	status := effectiveReservationStatus(current)
	if status == ReservationReserved {
		return current, nil
	}
	if status != ReservationOpen && status != ReservationReserving {
		return current, ErrStakeLocked
	}
	if status == ReservationOpen {
		stake := minimumStake(current.Players)
		if stake <= 0 {
			return current, ErrInvalidStake
		}
		expiresAt := s.Now().UTC().Add(ReservedLobbyLifetime)
		current, err = s.Store.Update(ctx, current.ID, func(game *GameRecord) error {
			if game.Started ||
				effectiveLifecycle(*game) != LifecycleLobby ||
				!allPlayersReady(*game) ||
				effectiveReservationStatus(*game) != ReservationOpen ||
				minimumStake(game.Players) != stake {
				return ErrConcurrentUpdate
			}
			game.IntendedStakeCoins = stake
			game.ReservationStatus = ReservationReserving
			game.ReservationError = ""
			game.LobbyExpiresAt = expiresAt
			game.UpdatedAt = s.Now().UTC()
			return nil
		})
		if err != nil {
			return GameRecord{}, err
		}
	}
	// The shortened lease is the recovery boundary for every ambiguous or
	// partial debit. Do not touch a wallet until its expiry delivery is
	// durably accepted. Retrying ReservationReserving repeats this enqueue;
	// stale deliveries are repaired by RunLobbyExpiry.
	if err = s.scheduleLobbyExpiry(ctx, current); err != nil {
		return GameRecord{}, fmt.Errorf("schedule reserved preferans lobby expiry: %w", err)
	}

	stake := current.IntendedStakeCoins
	if stake <= 0 {
		stake = minimumStake(current.Players)
	}
	if stake <= 0 {
		return current, ErrInvalidStake
	}

	// Recheck balances before any new debit. Already-recorded reservations are
	// never touched again.
	for seat, player := range current.Players {
		if !player.IsHuman() || current.StakeReserved[seat] || current.StakeAttempted[seat] {
			continue
		}
		balance, balanceErr := s.Wallet.Balance(ctx, player.UserID)
		if balanceErr != nil {
			s.setReservationError(ctx, current.ID, fmt.Sprintf("read %s balance: %v", player.Name, balanceErr))
			return GameRecord{}, fmt.Errorf("read %s coin balance: %w", player.Name, balanceErr)
		}
		if balance < stake {
			err := fmt.Errorf(
				"%w: %s offered %d coins but only %d are available",
				ErrInvalidStake, player.Name, stake, balance,
			)
			s.setReservationError(ctx, current.ID, err.Error())
			return GameRecord{}, err
		}
	}

	for seat, player := range current.Players {
		if !player.IsHuman() || current.StakeReserved[seat] {
			continue
		}
		if !current.StakeAttempted[seat] {
			current, err = s.Store.Update(ctx, current.ID, func(game *GameRecord) error {
				if game.Started ||
					effectiveLifecycle(*game) != LifecycleLobby ||
					effectiveReservationStatus(*game) != ReservationReserving ||
					game.IntendedStakeCoins != stake ||
					seat >= len(game.Players) ||
					game.Players[seat].UserID != player.UserID {
					return ErrConcurrentUpdate
				}
				game.StakeAttempted[seat] = true
				game.UpdatedAt = s.Now().UTC()
				return nil
			})
			if err != nil {
				return GameRecord{}, err
			}
		}
		if err = s.Wallet.Stake(
			ctx,
			player.UserID,
			stake,
			reservationKey(current.ID, player.UserID),
		); err != nil {
			s.setReservationError(ctx, current.ID, fmt.Sprintf("reserve %s stake: %v", player.Name, err))
			return GameRecord{}, fmt.Errorf("reserve %s stake: %w", player.Name, err)
		}
		current, err = s.Store.Update(ctx, current.ID, func(game *GameRecord) error {
			if effectiveReservationStatus(*game) != ReservationReserving ||
				game.IntendedStakeCoins != stake ||
				seat >= len(game.Players) ||
				game.Players[seat].UserID != player.UserID {
				return ErrConcurrentUpdate
			}
			game.StakeReserved[seat] = true
			game.UpdatedAt = s.Now().UTC()
			return nil
		})
		if err != nil {
			return GameRecord{}, err
		}
	}

	current, err = s.Store.Update(ctx, current.ID, func(game *GameRecord) error {
		if game.Started ||
			effectiveLifecycle(*game) != LifecycleLobby ||
			effectiveReservationStatus(*game) != ReservationReserving ||
			game.IntendedStakeCoins != stake {
			return ErrConcurrentUpdate
		}
		for seat, player := range game.Players {
			if player.IsHuman() && !game.StakeReserved[seat] {
				return ErrConcurrentUpdate
			}
		}
		game.StakeCoins = stake
		game.ReservationStatus = ReservationReserved
		game.ReservationError = ""
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	return current, err
}

func minimumStake(players []Player) int {
	minimum := 0
	for _, player := range players {
		if player.MaxStakeCoins <= 0 {
			return 0
		}
		if minimum == 0 || player.MaxStakeCoins < minimum {
			minimum = player.MaxStakeCoins
		}
	}
	return minimum
}

func allPlayersReady(game GameRecord) bool {
	if len(game.Players) != preferans.PlayerCount {
		return false
	}
	for _, player := range game.Players {
		if !player.Ready {
			return false
		}
		if player.IsHuman() && (player.ChatID == 0 || player.MessageID == 0) {
			return false
		}
	}
	return true
}

func playersReadyAndReserved(game GameRecord) bool {
	if game.StakeCoins <= 0 ||
		effectiveReservationStatus(game) != ReservationReserved ||
		!allPlayersReady(game) {
		return false
	}
	for seat, player := range game.Players {
		if player.IsHuman() && !game.StakeReserved[seat] {
			return false
		}
	}
	return true
}

func anyStakeReserved(reserved [3]bool) bool {
	return reserved[0] || reserved[1] || reserved[2]
}

func reservationKey(gameID, userID string) string {
	return "preferans:" + gameID + ":reserve:" + userID
}
