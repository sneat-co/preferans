// Copyright 2026 Sneat.app

package dal4preferans

import (
	"context"
	json "encoding/json/v2"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/record"
	"github.com/sneat-co/preferans/server-go/facade4preferans"
	"github.com/sneat-co/preferans/server-go/preferans"
)

func TestEncodeGameStoresStartedEngineAsSingleBlob(t *testing.T) {
	game := startedGameRecord(t)

	persisted, err := encodeGame(game)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.SchemaVersion != persistedGameSchemaVersion {
		t.Fatalf("SchemaVersion = %d", persisted.SchemaVersion)
	}
	if len(persisted.RecordJSON) == 0 {
		t.Fatal("RecordJSON is empty")
	}

	// The Firestore-facing structure contains only scalars and a byte blob. In
	// particular, Engine.Hands can no longer become an array of card arrays.
	data, err := json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err = json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 2 || fields["schemaVersion"] == nil || fields["recordJSON"] == nil {
		t.Fatalf("persisted fields = %#v", fields)
	}

	decoded, err := decodeGame(game.ID, persisted)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, game) {
		t.Fatalf("round trip mismatch:\n got: %#v\nwant: %#v", decoded, game)
	}
}

func TestLoadGameFallsBackToLegacyFieldWiseRecord(t *testing.T) {
	legacy := startedGameRecord(t)
	getter := &legacyGetter{game: legacy}

	got, err := loadGame(context.Background(), getter, legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if getter.calls != 2 {
		t.Fatalf("Get calls = %d, want 2", getter.calls)
	}
	if !reflect.DeepEqual(got, legacy) {
		t.Fatalf("legacy load mismatch:\n got: %#v\nwant: %#v", got, legacy)
	}
}

func TestLoadGameReadsBlobWithoutLegacyFallback(t *testing.T) {
	game := startedGameRecord(t)
	persisted, err := encodeGame(game)
	if err != nil {
		t.Fatal(err)
	}
	getter := &legacyGetter{persisted: persisted}

	got, err := loadGame(context.Background(), getter, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if getter.calls != 1 {
		t.Fatalf("Get calls = %d, want 1", getter.calls)
	}
	if !reflect.DeepEqual(got, game) {
		t.Fatalf("blob load mismatch:\n got: %#v\nwant: %#v", got, game)
	}
}

type legacyGetter struct {
	persisted persistedGameRecord
	game      facade4preferans.GameRecord
	calls     int
}

func (g *legacyGetter) Get(_ context.Context, rec record.Record) error {
	g.calls++
	rec.SetError(nil)
	switch data := rec.Data().(type) {
	case *persistedGameRecord:
		*data = g.persisted
	case *facade4preferans.GameRecord:
		*data = g.game
	default:
		panic("unexpected record data type")
	}
	return nil
}

func startedGameRecord(t *testing.T) facade4preferans.GameRecord {
	t.Helper()
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	engine.LastDeal = &preferans.DealSummary{
		Deal:     1,
		Contract: preferans.GameContract(6, preferans.Spades),
		Declarer: 0,
		Reason:   preferans.DealEndAllTricksPlayed,
	}
	aiWarning := &facade4preferans.AIWarning{
		Code:              facade4preferans.AIWarningTransportFailures,
		Model:             facade4preferans.ModelSonnet,
		Attempts:          3,
		TransportFailures: 2,
	}
	return facade4preferans.GameRecord{
		ID:         "reserved-game",
		HostUserID: "host",
		Players: []facade4preferans.Player{
			{
				UserID: "host", Name: "Host", Kind: facade4preferans.PlayerHuman,
				MaxStakeCoins: 50, Ready: true,
			},
			{
				UserID: "random:1", Name: "Random player", Kind: facade4preferans.PlayerRandom,
				MaxStakeCoins: 50, Ready: true,
			},
			{
				UserID: "random:2", Name: "Random player", Kind: facade4preferans.PlayerRandom,
				MaxStakeCoins: 50, Ready: true,
			},
		},
		PointsPerCoin:      10,
		Lifecycle:          facade4preferans.LifecycleActive,
		StakeCoins:         50,
		IntendedStakeCoins: 50,
		ReservationStatus:  facade4preferans.ReservationReserved,
		ReservationError:   "rpc error: internal storage detail",
		StakeAttempted:     [3]bool{true, false, false},
		StakeReserved:      [3]bool{true, false, false},
		Engine:             engine,
		LastAIWarningData:  aiWarning,
		Started:            true,
		Revision:           7,
		CreatedAt:          time.Date(2026, time.July, 26, 12, 0, 0, 0, time.UTC),
		UpdatedAt:          time.Date(2026, time.July, 26, 12, 1, 0, 0, time.UTC),
	}
}
