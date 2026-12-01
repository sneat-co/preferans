// Copyright 2026 Sneat.app

// Package dal4preferans persists Preferans facade records through DALgo.
package dal4preferans

import (
	"context"
	jsonv1 "encoding/json"
	json "encoding/json/v2"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/preferans/server-go/facade4preferans"
)

const extensionID = "preferans"
const gamesCollection = "games"

type Store struct {
	DB dal.DB
}

var _ facade4preferans.Store = Store{}

// persistedGameRecord stores the complete game as an opaque blob. Preferans
// hands are naturally represented as an array of card arrays, but Firestore
// does not support arrays nested directly inside arrays. Keeping the facade
// record in one blob also prevents future engine shapes from accidentally
// becoming invalid Firestore documents.
type persistedGameRecord struct {
	SchemaVersion int    `json:"schemaVersion" firestore:"schemaVersion"`
	RecordJSON    []byte `json:"recordJSON" firestore:"recordJSON"`
}

const persistedGameSchemaVersion = 1

type persistedGameEntry = record.DataWithID[string, *persistedGameRecord]
type legacyGameEntry = record.DataWithID[string, *facade4preferans.GameRecord]

func gameKey(gameID string) *record.Key {
	parent := record.NewKeyWithID("ext", extensionID)
	return record.NewKeyWithParentAndID(parent, gamesCollection, gameID)
}

func newPersistedGameEntry(gameID string) persistedGameEntry {
	return record.NewDataWithID(gameID, gameKey(gameID), new(persistedGameRecord))
}

func newLegacyGameEntry(gameID string) legacyGameEntry {
	return record.NewDataWithID(gameID, gameKey(gameID), new(facade4preferans.GameRecord))
}

var jsonMarshal = func(v any) ([]byte, error) { return json.Marshal(v, jsonv1.DefaultOptionsV1()) }

func encodeGame(game facade4preferans.GameRecord) (persistedGameRecord, error) {
	recordJSON, err := jsonMarshal(game)
	if err != nil {
		return persistedGameRecord{}, fmt.Errorf("encode preferans game %q: %w", game.ID, err)
	}
	return persistedGameRecord{
		SchemaVersion: persistedGameSchemaVersion,
		RecordJSON:    recordJSON,
	}, nil
}

func decodeGame(gameID string, persisted persistedGameRecord) (facade4preferans.GameRecord, error) {
	if persisted.SchemaVersion != persistedGameSchemaVersion {
		return facade4preferans.GameRecord{}, fmt.Errorf(
			"decode preferans game %q: unsupported schema version %d",
			gameID,
			persisted.SchemaVersion,
		)
	}
	var game facade4preferans.GameRecord
	if err := json.Unmarshal(persisted.RecordJSON, &game, jsonv1.DefaultOptionsV1()); err != nil {
		return facade4preferans.GameRecord{}, fmt.Errorf("decode preferans game %q: %w", gameID, err)
	}
	return game, nil
}

type gameGetter interface {
	Get(ctx context.Context, game record.Record) error
}

// loadGame reads the blob representation first, then falls back to the
// field-wise layout used before schema version 1. The next successful Update
// replaces a legacy document with the blob representation, preserving wallet
// reservation state while migrating it in place.
func loadGame(
	ctx context.Context,
	getter gameGetter,
	gameID string,
) (facade4preferans.GameRecord, error) {
	entry := newPersistedGameEntry(gameID)
	if err := getter.Get(ctx, entry.Record); err != nil {
		if record.IsNotFound(err) {
			return facade4preferans.GameRecord{}, facade4preferans.ErrGameNotFound
		}
		return facade4preferans.GameRecord{}, err
	}
	if entry.Data.SchemaVersion != 0 || len(entry.Data.RecordJSON) != 0 {
		return decodeGame(gameID, *entry.Data)
	}

	legacy := newLegacyGameEntry(gameID)
	if err := getter.Get(ctx, legacy.Record); err != nil {
		if record.IsNotFound(err) {
			return facade4preferans.GameRecord{}, facade4preferans.ErrGameNotFound
		}
		return facade4preferans.GameRecord{}, err
	}
	return *legacy.Data, nil
}

func (s Store) Create(ctx context.Context, game facade4preferans.GameRecord) error {
	persisted, err := encodeGame(game)
	if err != nil {
		return err
	}
	entry := newPersistedGameEntry(game.ID)
	*entry.Data = persisted
	return s.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, entry.Record)
	})
}

func (s Store) Get(ctx context.Context, gameID string) (facade4preferans.GameRecord, error) {
	return loadGame(ctx, s.DB, gameID)
}

func (s Store) Update(
	ctx context.Context,
	gameID string,
	apply func(*facade4preferans.GameRecord) error,
) (result facade4preferans.GameRecord, err error) {
	err = s.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		game, err := loadGame(ctx, tx, gameID)
		if err != nil {
			return err
		}
		if err := apply(&game); err != nil {
			return err
		}
		game.Revision++
		if err := game.Validate(); err != nil {
			return err
		}
		persisted, err := encodeGame(game)
		if err != nil {
			return err
		}
		entry := newPersistedGameEntry(gameID)
		*entry.Data = persisted
		result = game
		return tx.Set(ctx, entry.Record)
	})
	return result, err
}
