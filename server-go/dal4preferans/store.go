// Copyright 2026 Sneat.app

// Package dal4preferans persists Preferans facade records through DALgo.
package dal4preferans

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-games/preferans/server-go/facade4preferans"
)

const extensionID = "preferans"
const gamesCollection = "games"

type Store struct {
	DB dal.DB
}

var _ facade4preferans.Store = Store{}

type gameEntry = record.DataWithID[string, *facade4preferans.GameRecord]

func newGameEntry(gameID string) gameEntry {
	parent := record.NewKeyWithID("ext", extensionID)
	key := record.NewKeyWithParentAndID(parent, gamesCollection, gameID)
	return record.NewDataWithID(gameID, key, new(facade4preferans.GameRecord))
}

func (s Store) Create(ctx context.Context, game facade4preferans.GameRecord) error {
	entry := newGameEntry(game.ID)
	*entry.Data = game
	return s.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, entry.Record)
	})
}

func (s Store) Get(ctx context.Context, gameID string) (facade4preferans.GameRecord, error) {
	entry := newGameEntry(gameID)
	if err := s.DB.Get(ctx, entry.Record); err != nil {
		if record.IsNotFound(err) {
			return facade4preferans.GameRecord{}, facade4preferans.ErrGameNotFound
		}
		return facade4preferans.GameRecord{}, err
	}
	return *entry.Data, nil
}

func (s Store) Update(
	ctx context.Context,
	gameID string,
	apply func(*facade4preferans.GameRecord) error,
) (result facade4preferans.GameRecord, err error) {
	err = s.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		entry := newGameEntry(gameID)
		if err := tx.Get(ctx, entry.Record); err != nil {
			if record.IsNotFound(err) {
				return facade4preferans.ErrGameNotFound
			}
			return err
		}
		if err := apply(entry.Data); err != nil {
			return err
		}
		entry.Data.Revision++
		if err := entry.Data.Validate(); err != nil {
			return err
		}
		result = *entry.Data
		return tx.Set(ctx, entry.Record)
	})
	return result, err
}
