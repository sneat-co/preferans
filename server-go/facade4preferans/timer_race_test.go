// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type timerRevisionRaceStore struct {
	base *MemoryStore

	mu               sync.Mutex
	beforeNextUpdate func(context.Context, string, *MemoryStore) error
	updateCalls      int
}

func newTimerRevisionRaceStore(
	beforeNextUpdate func(context.Context, string, *MemoryStore) error,
) *timerRevisionRaceStore {
	return &timerRevisionRaceStore{
		base:             NewMemoryStore(),
		beforeNextUpdate: beforeNextUpdate,
	}
}

func (s *timerRevisionRaceStore) Create(ctx context.Context, game GameRecord) error {
	return s.base.Create(ctx, game)
}

func (s *timerRevisionRaceStore) Get(ctx context.Context, gameID string) (GameRecord, error) {
	return s.base.Get(ctx, gameID)
}

func (s *timerRevisionRaceStore) Update(
	ctx context.Context,
	gameID string,
	apply func(*GameRecord) error,
) (GameRecord, error) {
	s.mu.Lock()
	s.updateCalls++
	beforeUpdate := s.beforeNextUpdate
	s.beforeNextUpdate = nil
	s.mu.Unlock()

	if beforeUpdate != nil {
		if err := beforeUpdate(ctx, gameID, s.base); err != nil {
			return GameRecord{}, err
		}
	}
	return s.base.Update(ctx, gameID, apply)
}

func (s *timerRevisionRaceStore) UpdateCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateCalls
}

func TestArmTurnTimerRetriesPresentationOnlyRevisionConflict(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	record := timerRaceRecord(t, now)
	store := newTimerRevisionRaceStore(func(
		ctx context.Context,
		gameID string,
		base *MemoryStore,
	) error {
		_, err := base.Update(ctx, gameID, func(current *GameRecord) error {
			// Another waiting player's UI preference is unrelated to the
			// current actor and must not make timer arming disappear.
			current.Players[0].HandLayout = HandLayoutTable
			current.Players[0].Locale = LocaleRussian
			return nil
		})
		return err
	})
	if err := store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	scheduler := &fakeTimeoutScheduler{}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Scheduler = scheduler

	if err := service.armTurnTimer(ctx, record.ID); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if store.UpdateCalls() != 2 {
		t.Fatalf("timer update attempts = %d, want 2", store.UpdateCalls())
	}
	if got.Players[0].HandLayout != HandLayoutTable ||
		got.Players[0].Locale != LocaleRussian {
		t.Fatalf("presentation update was lost: %+v", got.Players[0])
	}
	if got.TurnNonce != record.TurnNonce+1 ||
		!got.TurnDeadline.Equal(now.Add(30*time.Second)) {
		t.Fatalf("armed turn nonce=%d deadline=%s",
			got.TurnNonce, got.TurnDeadline)
	}
	if len(scheduler.jobs) != 1 ||
		scheduler.jobs[0].nonce != got.TurnNonce ||
		!scheduler.jobs[0].dueAt.Equal(got.TurnDeadline) {
		t.Fatalf("scheduled jobs = %+v, armed turn = %+v", scheduler.jobs, got)
	}
}

func TestRunTurnTimeoutRetriesPresentationOnlyRevisionConflict(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 30, 0, time.UTC)
	record := timerRaceRecord(t, now)
	record.TurnDeadline = now.Add(-time.Second)
	originalNonce := record.TurnNonce
	originalSeat := record.Engine.Current
	store := newTimerRevisionRaceStore(func(
		ctx context.Context,
		gameID string,
		base *MemoryStore,
	) error {
		_, err := base.Update(ctx, gameID, func(current *GameRecord) error {
			current.Players[0].HandLayout = HandLayoutSingleRow
			current.Players[0].Locale = LocaleRussian
			return nil
		})
		return err
	})
	if err := store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	scheduler := &fakeTimeoutScheduler{}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Scheduler = scheduler

	if err := service.RunTurnTimeout(ctx, record.ID, originalNonce); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Engine.Auction.History) != 1 {
		t.Fatalf("auction history = %+v, want one automatic action",
			got.Engine.Auction.History)
	}
	call := got.Engine.Auction.History[0]
	if call.Seat != originalSeat || call.Action.Type != preferans.ActionPass {
		t.Fatalf("automatic action = %+v, want seat %d pass", call, originalSeat)
	}
	if got.Players[0].HandLayout != HandLayoutSingleRow ||
		got.Players[0].Locale != LocaleRussian {
		t.Fatalf("presentation update was lost: %+v", got.Players[0])
	}
	if got.LastAutoMove == "" {
		t.Fatal("automatic move notice was not recorded")
	}
	if len(scheduler.jobs) != 1 ||
		scheduler.jobs[0].nonce != got.TurnNonce ||
		!scheduler.jobs[0].dueAt.Equal(got.TurnDeadline) {
		t.Fatalf("next turn was not armed exactly once: jobs=%+v turn=%+v",
			scheduler.jobs, got)
	}
}

func TestArmTurnTimerDoesNotOverwriteGenuineTurnProgression(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	record := timerRaceRecord(t, now)
	originalSeat := record.Engine.Current
	store := newTimerRevisionRaceStore(func(
		ctx context.Context,
		gameID string,
		base *MemoryStore,
	) error {
		_, err := base.Update(ctx, gameID, func(current *GameRecord) error {
			if err := current.Engine.Apply(
				originalSeat,
				preferans.Action{Type: preferans.ActionPass},
			); err != nil {
				return err
			}
			current.TurnNonce++
			current.TurnDeadline = time.Time{}
			return nil
		})
		return err
	})
	if err := store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	scheduler := &fakeTimeoutScheduler{}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Scheduler = scheduler

	if err := service.armTurnTimer(ctx, record.ID); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Engine.Auction.History) != 1 ||
		got.Engine.Current == originalSeat ||
		got.TurnNonce != record.TurnNonce+1 {
		t.Fatalf("genuine turn progression was overwritten: %+v", got)
	}
	if !got.TurnDeadline.IsZero() || len(scheduler.jobs) != 0 {
		t.Fatalf("stale armer scheduled the progressed turn: deadline=%s jobs=%+v",
			got.TurnDeadline, scheduler.jobs)
	}
}

func TestRunTurnTimeoutDoesNotOverwriteGenuineTurnProgression(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 30, 0, time.UTC)
	record := timerRaceRecord(t, now)
	record.TurnDeadline = now.Add(-time.Second)
	originalNonce := record.TurnNonce
	originalSeat := record.Engine.Current
	store := newTimerRevisionRaceStore(func(
		ctx context.Context,
		gameID string,
		base *MemoryStore,
	) error {
		_, err := base.Update(ctx, gameID, func(current *GameRecord) error {
			if err := current.Engine.Apply(
				originalSeat,
				preferans.Action{Type: preferans.ActionPass},
			); err != nil {
				return err
			}
			current.TurnNonce++
			current.TurnDeadline = time.Time{}
			return nil
		})
		return err
	})
	if err := store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	scheduler := &fakeTimeoutScheduler{}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Scheduler = scheduler

	if err := service.RunTurnTimeout(ctx, record.ID, originalNonce); err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Engine.Auction.History) != 1 ||
		got.Engine.Current == originalSeat ||
		got.TurnNonce != originalNonce+1 {
		t.Fatalf("genuine turn progression was overwritten: %+v", got)
	}
	if got.LastAutoMove != "" {
		t.Fatalf("stale timeout recorded an automatic move: %q", got.LastAutoMove)
	}
	if !got.TurnDeadline.IsZero() || len(scheduler.jobs) != 0 {
		t.Fatalf("stale timeout armed the progressed turn: deadline=%s jobs=%+v",
			got.TurnDeadline, scheduler.jobs)
	}
}

func timerRaceRecord(t *testing.T, now time.Time) GameRecord {
	t.Helper()
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	return GameRecord{
		ID:                "timer-race",
		HostUserID:        "p0",
		Started:           true,
		Lifecycle:         LifecycleActive,
		PointsPerCoin:     10,
		StakeCoins:        50,
		ReservationStatus: ReservationReserved,
		MoveTimeout:       30,
		AWOLStrategy:      AWOLWorst,
		TurnNonce:         10,
		Engine:            engine,
		Players: []Player{
			{
				UserID:        "p0",
				Name:          "P0",
				Kind:          PlayerHuman,
				HandLayout:    HandLayoutBySuit,
				Locale:        LocaleEnglish,
				MaxStakeCoins: 50,
				Ready:         true,
			},
			{
				UserID:        "p1",
				Name:          "P1",
				Kind:          PlayerHuman,
				HandLayout:    HandLayoutBySuit,
				Locale:        LocaleEnglish,
				MaxStakeCoins: 50,
				Ready:         true,
			},
			{
				UserID:        "p2",
				Name:          "P2",
				Kind:          PlayerHuman,
				HandLayout:    HandLayoutBySuit,
				Locale:        LocaleEnglish,
				MaxStakeCoins: 50,
				Ready:         true,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}
