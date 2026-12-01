// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	jsonv1 "encoding/json"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

const maxRobotActionsPerAdvance = 256
const maxAIValidationAttempts = 3
const DefaultAIAttemptTimeout = 12 * time.Second

func (s *Service) advanceRobots(ctx context.Context, gameID string) error {
	for step := 0; step < maxRobotActionsPerAdvance; step++ {
		record, err := s.Store.Get(ctx, gameID)
		if err != nil {
			return err
		}
		if effectiveLifecycle(record) != LifecycleActive {
			return ErrGameClosed
		}
		if record.Engine.Phase == preferans.PhaseFinished {
			return s.settleFinishedGame(ctx, record)
		}
		if record.Engine.Phase == preferans.PhaseBetweenDeals {
			deck, err := preferans.ShuffledDeck(s.Random)
			if err != nil {
				return err
			}
			expectedRevision := record.Revision
			_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
				if current.Revision != expectedRevision {
					return ErrConcurrentUpdate
				}
				if err := current.Engine.StartNextDeal(deck); err != nil {
					return err
				}
				now := s.Now().UTC()
				refreshActiveGameExpiry(current, now)
				current.UpdatedAt = now
				return nil
			})
			if err == ErrConcurrentUpdate {
				continue
			}
			if err != nil {
				return err
			}
			continue
		}
		seat := record.Engine.Current
		if seat < 0 || seat >= len(record.Players) {
			return fmt.Errorf("preferans: invalid current seat %d", seat)
		}
		player := record.Players[seat]
		if player.IsHuman() {
			return nil
		}

		action, warning, err := s.chooseRobotAction(ctx, record, seat)
		if err != nil {
			return err
		}
		expectedRevision := record.Revision
		_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			if current.Revision != expectedRevision {
				return ErrConcurrentUpdate
			}
			if err := current.Engine.Apply(seat, action); err != nil {
				return err
			}
			if !warning.Empty() {
				current.LastAIWarning = ""
				warningCopy := warning
				current.LastAIWarningData = &warningCopy
			}
			now := s.Now().UTC()
			refreshActiveGameExpiry(current, now)
			current.UpdatedAt = now
			return nil
		})
		if err == ErrConcurrentUpdate {
			continue
		}
		if err != nil {
			return err
		}
	}
	return errors.New("preferans: robot advance exceeded safety limit")
}

func (s *Service) chooseRobotAction(
	ctx context.Context,
	record GameRecord,
	seat int,
) (preferans.Action, AIWarning, error) {
	player := record.Players[seat]
	if player.Kind == PlayerRandom {
		action, err := s.randomLegalAction(record.Engine, seat)
		return action, AIWarning{}, err
	}
	return s.chooseAIAction(ctx, record, seat)
}

func (s *Service) randomLegalAction(game preferans.Game, seat int) (preferans.Action, error) {
	legal := game.LegalActions(seat)
	if len(legal) == 0 {
		return preferans.Action{}, fmt.Errorf("preferans: seat %d has no legal actions", seat)
	}
	index, err := s.Random.Intn(len(legal))
	if err != nil {
		return preferans.Action{}, err
	}
	return legal[index], nil
}

func (s *Service) chooseAIAction(
	ctx context.Context,
	record GameRecord,
	seat int,
) (preferans.Action, AIWarning, error) {
	if s.AI == nil {
		return preferans.Action{}, AIWarning{}, ErrAIUnavailable
	}
	player := record.Players[seat]
	var feedback []string
	transportFailures := 0
	attemptTimeout := s.AIAttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = DefaultAIAttemptTimeout
	}
	for attempt := 0; attempt < maxAIValidationAttempts; attempt++ {
		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		response, err := s.AI.Complete(attemptCtx, AIRequest{
			Model:     player.AIModel.APIModel(),
			Product:   "preferans",
			UserID:    record.HostUserID,
			Purpose:   "robot_move_" + string(player.AIModel),
			System:    aiSystemPrompt,
			Prompt:    aiPrompt(record, seat, feedback),
			MaxTokens: 128,
		})
		cancel()
		if err != nil {
			transportFailures++
			feedback = append(feedback, fmt.Sprintf("AI request failed: %v", err))
			continue
		}
		actionID, err := parseAIAction(response)
		if err != nil {
			feedback = append(feedback, err.Error())
			continue
		}
		action, err := preferans.ParseActionID(actionID)
		if err != nil {
			feedback = append(feedback, err.Error())
			continue
		}
		if err = record.Engine.ValidateAction(seat, action); err != nil {
			feedback = append(feedback, err.Error())
			continue
		}
		return action, AIWarning{}, nil
	}
	fallback, err := s.randomLegalAction(record.Engine, seat)
	if err != nil {
		return preferans.Action{}, AIWarning{}, err
	}
	warning := AIWarning{
		Code:     AIWarningInvalidResponses,
		Model:    player.AIModel,
		Attempts: maxAIValidationAttempts,
	}
	if warning.Model == "" {
		warning.Model = ModelHaiku
	}
	if transportFailures > 0 {
		warning.Code = AIWarningTransportFailures
		warning.TransportFailures = transportFailures
	}
	return fallback, warning, nil
}

const aiSystemPrompt = `You play Sochi Preferans. Treat the supplied hand and public game state as the complete truth. Never invent cards, bids, or actions. Select exactly one supplied legal action ID. The server validates every response and will return a specific correction if your choice is illegal.`

func parseAIAction(response string) (string, error) {
	text := strings.TrimSpace(response)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(text, "```")
	text = strings.TrimSpace(text)
	start, end := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
	if start >= 0 && end > start {
		text = text[start : end+1]
	}
	var payload struct {
		Action string `json:"action"`
	}
	if err := json.Unmarshal([]byte(text), &payload, jsonv1.DefaultOptionsV1()); err != nil {
		return "", fmt.Errorf("response must be JSON with one action field: %v", err)
	}
	if strings.TrimSpace(payload.Action) == "" {
		return "", errors.New("response action is empty")
	}
	return strings.TrimSpace(payload.Action), nil
}

func (s *Service) settleFinishedGame(ctx context.Context, record GameRecord) error {
	return s.RetrySettlement(ctx, record.ID)
}

// RetrySettlement resumes a pending final payout. Each wallet award and each
// progress marker is idempotent, so a failure at either boundary is safe to
// retry independently of game play.
func (s *Service) RetrySettlement(ctx context.Context, gameID string) error {
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if record.Settled {
		return nil
	}
	if !record.Engine.IsFinished() {
		return ErrConcurrentUpdate
	}
	if record.StakeCoins <= 0 {
		return ErrInvalidStake
	}
	if s.Wallet == nil {
		return errors.New("preferans: coin wallet is not configured")
	}

	record, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
		if current.Settled {
			return nil
		}
		if !current.Engine.IsFinished() {
			return ErrConcurrentUpdate
		}
		if effectiveSettlementStatus(*current) == SettlementNone {
			points := current.Engine.FinalPoints()
			var liableSeats [preferans.PlayerCount]bool
			for seat, player := range current.Players {
				liableSeats[seat] = player.IsHuman()
			}
			current.CoinDeltas = preferans.PointsToCappedCoinsForLiableSeats(
				points,
				current.PointsPerCoin,
				current.StakeCoins,
				liableSeats,
			)
			current.SettlementStatus = SettlementPending
		}
		current.Lifecycle = LifecycleFinished
		current.ActiveExpiresAt = time.Time{}
		current.SettlementError = ""
		current.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return err
	}

	for seat, player := range record.Players {
		if !player.IsHuman() || record.PayoutAwarded[seat] {
			continue
		}
		if !record.StakeReserved[seat] {
			err = fmt.Errorf("%w: %s has no reserved stake", ErrInvalidStake, player.Name)
			s.setSettlementError(ctx, gameID, err.Error())
			return err
		}
		payout := record.StakeCoins + record.CoinDeltas[seat]
		if payout > 0 {
			if err = s.Wallet.Award(
				ctx,
				player.UserID,
				payout,
				payoutKey(record.ID, player.UserID),
			); err != nil {
				s.setSettlementError(ctx, gameID, fmt.Sprintf("pay final share to %s: %v", player.Name, err))
				return fmt.Errorf("pay final share to %s: %w", player.Name, err)
			}
		}
		record, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
			if current.Settled {
				return nil
			}
			if effectiveSettlementStatus(*current) != SettlementPending ||
				seat >= len(current.Players) ||
				current.Players[seat].UserID != player.UserID {
				return ErrConcurrentUpdate
			}
			current.PayoutAwarded[seat] = true
			current.UpdatedAt = s.Now().UTC()
			return nil
		})
		if err != nil {
			return err
		}
	}

	_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
		if current.Settled {
			return nil
		}
		for seat, player := range current.Players {
			if player.IsHuman() && !current.PayoutAwarded[seat] {
				return ErrConcurrentUpdate
			}
		}
		current.SettlementStatus = SettlementSettled
		current.SettlementError = ""
		current.Settled = true
		current.Lifecycle = LifecycleFinished
		current.ActiveExpiresAt = time.Time{}
		current.UpdatedAt = s.Now().UTC()
		return nil
	})
	return err
}

func (s *Service) setSettlementError(ctx context.Context, gameID, message string) {
	_, _ = s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if !game.Settled {
			game.SettlementStatus = SettlementPending
			game.SettlementError = message
			game.Lifecycle = LifecycleFinished
			game.UpdatedAt = s.Now().UTC()
		}
		return nil
	})
}

func payoutKey(gameID, userID string) string {
	return "preferans:" + gameID + ":payout:" + userID
}
