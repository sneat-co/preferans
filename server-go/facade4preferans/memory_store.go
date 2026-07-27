// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"sync"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type MemoryStore struct {
	mu    sync.Mutex
	games map[string]GameRecord
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{games: make(map[string]GameRecord)}
}

func (s *MemoryStore) Create(_ context.Context, game GameRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.games[game.ID]; ok {
		return ErrConcurrentUpdate
	}
	s.games[game.ID] = cloneRecord(game)
	return nil
}

func (s *MemoryStore) Get(_ context.Context, gameID string) (GameRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	game, ok := s.games[gameID]
	if !ok {
		return GameRecord{}, ErrGameNotFound
	}
	return cloneRecord(game), nil
}

func (s *MemoryStore) Update(_ context.Context, gameID string, apply func(*GameRecord) error) (GameRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	game, ok := s.games[gameID]
	if !ok {
		return GameRecord{}, ErrGameNotFound
	}
	game = cloneRecord(game)
	if err := apply(&game); err != nil {
		return GameRecord{}, err
	}
	game.Revision++
	s.games[gameID] = cloneRecord(game)
	return cloneRecord(game), nil
}

func cloneRecord(record GameRecord) GameRecord {
	record.Players = append([]Player(nil), record.Players...)
	record.InlineInvites = append([]InlineInvite(nil), record.InlineInvites...)
	for seat, hand := range record.Engine.Hands {
		record.Engine.Hands[seat] = append([]preferans.Card(nil), hand...)
	}
	record.Engine.Talon = append([]preferans.Card(nil), record.Engine.Talon...)
	record.Engine.Discard = append([]preferans.Card(nil), record.Engine.Discard...)
	record.Engine.Auction.History = append([]preferans.AuctionCall(nil), record.Engine.Auction.History...)
	record.Engine.CurrentTrick = append([]preferans.PlayedCard(nil), record.Engine.CurrentTrick...)
	record.Engine.LastTrick = append([]preferans.PlayedCard(nil), record.Engine.LastTrick...)
	record.Engine.DealHistory = append([]preferans.DealSummary(nil), record.Engine.DealHistory...)
	if record.Engine.LastDeal != nil {
		lastDeal := *record.Engine.LastDeal
		record.Engine.LastDeal = &lastDeal
	}
	if record.LastAIWarningData != nil {
		lastAIWarning := *record.LastAIWarningData
		record.LastAIWarningData = &lastAIWarning
	}
	if record.LastAutoMoveData != nil {
		lastAutoMove := *record.LastAutoMoveData
		record.LastAutoMoveData = &lastAutoMove
	}
	return record
}
