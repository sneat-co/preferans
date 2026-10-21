// Copyright 2026 Sneat.app

package dal4preferans

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/preferans/server-go/facade4preferans"
)

type mockTx struct {
	dal.ReadwriteTransaction
	insert func(ctx context.Context, record record.Record, opts ...dal.InsertOption) error
	set    func(ctx context.Context, record record.Record) error
	get    func(ctx context.Context, record record.Record) error
}

func (m *mockTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	if m.insert != nil {
		return m.insert(ctx, r, opts...)
	}
	return nil
}

func (m *mockTx) Set(ctx context.Context, r record.Record) error {
	if m.set != nil {
		return m.set(ctx, r)
	}
	return nil
}

func (m *mockTx) Get(ctx context.Context, r record.Record) error {
	if m.get != nil {
		return m.get(ctx, r)
	}
	return nil
}

type mockDB struct {
	dal.DB
	tx       *mockTx
	get      func(ctx context.Context, r record.Record) error
	runTxErr error
}

func (m *mockDB) RunReadwriteTransaction(ctx context.Context, f func(ctx context.Context, tx dal.ReadwriteTransaction) error, _ ...dal.TransactionOption) error {
	if m.runTxErr != nil {
		return m.runTxErr
	}
	tx := m.tx
	if tx == nil {
		tx = &mockTx{}
	}
	return f(ctx, tx)
}

func (m *mockDB) Get(ctx context.Context, r record.Record) error {
	if m.get != nil {
		return m.get(ctx, r)
	}
	return nil
}

func TestEncodeGame_MarshalError(t *testing.T) {
	orig := jsonMarshal
	defer func() { jsonMarshal = orig }()
	jsonMarshal = func(any) ([]byte, error) { return nil, errors.New("marshal error") }

	_, err := encodeGame(startedGameRecord(t))
	require.ErrorContains(t, err, "marshal error")
}

func TestDecodeGame_Errors(t *testing.T) {
	_, err := decodeGame("g1", persistedGameRecord{SchemaVersion: 999})
	require.ErrorContains(t, err, "unsupported schema version")

	_, err = decodeGame("g1", persistedGameRecord{
		SchemaVersion: persistedGameSchemaVersion,
		RecordJSON:    []byte("invalid json"),
	})
	require.ErrorContains(t, err, "decode preferans game")
}

type errGetter struct {
	firstErr  error
	secondErr error
	calls     int
}

func (g *errGetter) Get(_ context.Context, rec record.Record) error {
	g.calls++
	if g.calls == 1 {
		return g.firstErr
	}
	return g.secondErr
}

func TestLoadGame_Errors(t *testing.T) {
	ctx := context.Background()

	// Persisted not found
	getter := &errGetter{firstErr: record.ErrRecordNotFound}
	_, err := loadGame(ctx, getter, "g1")
	require.ErrorIs(t, err, facade4preferans.ErrGameNotFound)

	// Persisted generic error
	getter = &errGetter{firstErr: errors.New("db fail")}
	_, err = loadGame(ctx, getter, "g1")
	require.ErrorContains(t, err, "db fail")

	// Legacy not found
	getter = &errGetter{secondErr: record.ErrRecordNotFound}
	_, err = loadGame(ctx, getter, "g1")
	require.ErrorIs(t, err, facade4preferans.ErrGameNotFound)

	// Legacy generic error
	getter = &errGetter{secondErr: errors.New("legacy db fail")}
	_, err = loadGame(ctx, getter, "g1")
	require.ErrorContains(t, err, "legacy db fail")
}

func TestStore_Create(t *testing.T) {
	ctx := context.Background()
	game := startedGameRecord(t)

	// encode error
	orig := jsonMarshal
	jsonMarshal = func(any) ([]byte, error) { return nil, errors.New("encode fail") }
	s := Store{DB: &mockDB{}}
	err := s.Create(ctx, game)
	require.ErrorContains(t, err, "encode fail")
	jsonMarshal = orig

	// transaction error
	s = Store{DB: &mockDB{runTxErr: errors.New("tx fail")}}
	err = s.Create(ctx, game)
	require.ErrorContains(t, err, "tx fail")

	// success
	s = Store{DB: &mockDB{}}
	err = s.Create(ctx, game)
	require.NoError(t, err)
}

func TestStore_Get(t *testing.T) {
	ctx := context.Background()
	game := startedGameRecord(t)
	persisted, _ := encodeGame(game)

	// DB Get error
	s := Store{DB: &mockDB{
		get: func(ctx context.Context, r record.Record) error {
			return errors.New("get fail")
		},
	}}
	_, err := s.Get(ctx, "g1")
	require.ErrorContains(t, err, "get fail")

	// DB Get success
	s = Store{DB: &mockDB{
		get: func(ctx context.Context, r record.Record) error {
			if entry, ok := r.Data().(*persistedGameRecord); ok {
				*entry = persisted
			}
			return nil
		},
	}}
	got, err := s.Get(ctx, "g1")
	require.NoError(t, err)
	require.Equal(t, game.ID, got.ID)
}

func TestStore_Update(t *testing.T) {
	ctx := context.Background()
	game := startedGameRecord(t)
	persisted, _ := encodeGame(game)

	// loadGame error in Update
	s := Store{DB: &mockDB{
		tx: &mockTx{
			get: func(ctx context.Context, r record.Record) error {
				return errors.New("load fail")
			},
		},
	}}
	_, err := s.Update(ctx, "g1", func(r *facade4preferans.GameRecord) error { return nil })
	require.ErrorContains(t, err, "load fail")

	// apply error
	s = Store{DB: &mockDB{
		tx: &mockTx{
			get: func(ctx context.Context, r record.Record) error {
				if entry, ok := r.Data().(*persistedGameRecord); ok {
					*entry = persisted
				}
				return nil
			},
		},
	}}
	_, err = s.Update(ctx, "g1", func(r *facade4preferans.GameRecord) error {
		return errors.New("apply fail")
	})
	require.ErrorContains(t, err, "apply fail")

	// validate error
	_, err = s.Update(ctx, "g1", func(r *facade4preferans.GameRecord) error {
		r.ID = "" // invalid ID
		return nil
	})
	require.Error(t, err)

	// encode error
	orig := jsonMarshal
	jsonMarshal = func(any) ([]byte, error) { return nil, errors.New("encode in update fail") }
	_, err = s.Update(ctx, "g1", func(r *facade4preferans.GameRecord) error { return nil })
	require.ErrorContains(t, err, "encode in update fail")
	jsonMarshal = orig

	// Set error
	s = Store{DB: &mockDB{
		tx: &mockTx{
			get: func(ctx context.Context, r record.Record) error {
				if entry, ok := r.Data().(*persistedGameRecord); ok {
					*entry = persisted
				}
				return nil
			},
			set: func(ctx context.Context, r record.Record) error {
				return errors.New("set fail")
			},
		},
	}}
	_, err = s.Update(ctx, "g1", func(r *facade4preferans.GameRecord) error { return nil })
	require.ErrorContains(t, err, "set fail")

	// success
	s = Store{DB: &mockDB{
		tx: &mockTx{
			get: func(ctx context.Context, r record.Record) error {
				if entry, ok := r.Data().(*persistedGameRecord); ok {
					*entry = persisted
				}
				return nil
			},
		},
	}}
	updated, err := s.Update(ctx, "g1", func(r *facade4preferans.GameRecord) error {
		r.IntendedStakeCoins = 100
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 100, updated.IntendedStakeCoins)
}
