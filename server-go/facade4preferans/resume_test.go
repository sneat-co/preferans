// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type failingIntnSource struct {
	err error
}

func (s failingIntnSource) Intn(int) (int, error) {
	return 0, s.err
}

type retryableTurnScheduler struct {
	err  error
	jobs []retryableScheduledTurn
}

type retryableScheduledTurn struct {
	gameID string
	nonce  int64
	dueAt  time.Time
}

func (s *retryableTurnScheduler) ScheduleTurnTimeout(
	_ context.Context,
	gameID string,
	turnNonce int64,
	dueAt time.Time,
) error {
	if s.err != nil {
		return s.err
	}
	s.jobs = append(s.jobs, retryableScheduledTurn{
		gameID: gameID, nonce: turnNonce, dueAt: dueAt,
	})
	return nil
}

func TestResumeGameContinuesAfterCommittedHumanMoveRobotFailure(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 14, 0, 0, 0, time.UTC)
	game := activeExpiryGame(t, now)
	game.Players[2].Kind = PlayerRandom
	store := NewMemoryStore()
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Random = failingIntnSource{err: errInjected}

	actingSeat := game.Engine.Current
	view, err := service.Act(
		ctx,
		game.ID,
		game.Players[actingSeat].UserID,
		string(preferans.ActionPass),
		game.TurnNonce,
	)
	if !errors.Is(err, errInjected) {
		t.Fatalf("Act error = %v, want injected post-commit failure", err)
	}
	if !errors.Is(err, ErrProgressPending) {
		t.Fatalf("Act error = %v, want ErrProgressPending", err)
	}
	if view.GameID != game.ID {
		t.Fatalf("Act did not return durable current view: %+v", view)
	}
	committed, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(committed.Engine.Auction.History) != 1 ||
		committed.Engine.Auction.History[0].Seat != actingSeat ||
		committed.Engine.Current != 2 {
		t.Fatalf("committed human move was lost or replayed: %+v",
			committed.Engine.Auction)
	}

	service.Random = fixedRandom{}
	if err = service.ResumeGame(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	resumed, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(resumed.Engine.Auction.History) != 2 ||
		resumed.Engine.Auction.History[1].Seat != 2 ||
		resumed.Engine.Current != 0 {
		t.Fatalf("robot continuation did not resume exactly once: %+v",
			resumed.Engine.Auction)
	}
	if err = service.ResumeGame(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	again, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Engine.Auction.History) != 2 {
		t.Fatalf("idempotent resume replayed progress: %+v",
			again.Engine.Auction.History)
	}
}

func TestResumeGameRearmsTimerAfterSchedulingFailure(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 15, 0, 0, 0, time.UTC)
	game := activeExpiryGame(t, now)
	game.MoveTimeout = 30
	store := NewMemoryStore()
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	scheduler := &retryableTurnScheduler{err: errInjected}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Scheduler = scheduler

	actingSeat := game.Engine.Current
	view, err := service.Act(
		ctx,
		game.ID,
		game.Players[actingSeat].UserID,
		string(preferans.ActionPass),
		game.TurnNonce,
	)
	if !errors.Is(err, errInjected) {
		t.Fatalf("Act error = %v, want timer scheduling failure", err)
	}
	if !errors.Is(err, ErrProgressPending) {
		t.Fatalf("Act error = %v, want ErrProgressPending", err)
	}
	if view.GameID != game.ID {
		t.Fatalf("Act did not return committed view: %+v", view)
	}
	afterFailure, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterFailure.Engine.Auction.History) != 1 ||
		!afterFailure.TurnDeadline.IsZero() {
		t.Fatalf("failed timer arm was not retryable: %+v", afterFailure)
	}

	scheduler.err = nil
	if err = service.ResumeGame(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	afterResume, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterResume.Engine.Auction.History) != 1 ||
		afterResume.TurnDeadline.IsZero() ||
		len(scheduler.jobs) != 1 ||
		scheduler.jobs[0].nonce != afterResume.TurnNonce {
		t.Fatalf("timer recovery result game=%+v jobs=%+v",
			afterResume, scheduler.jobs)
	}
}

func TestTimeoutRedeliveryResumesPostCommitRobotFailureWithoutReplay(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 15, 30, 0, 0, time.UTC)
	game := activeExpiryGame(t, now)
	game.Players[2].Kind = PlayerRandom
	game.MoveTimeout = 30
	game.AWOLStrategy = AWOLWorst
	game.TurnNonce = 5
	game.TurnDeadline = now
	store := NewMemoryStore()
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	scheduler := new(retryableTurnScheduler)
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Random = failingIntnSource{err: errInjected}
	service.Scheduler = scheduler

	err := service.RunTurnTimeout(ctx, game.ID, game.TurnNonce)
	if !errors.Is(err, ErrProgressPending) || !errors.Is(err, errInjected) {
		t.Fatalf("timeout error = %v, want committed retryable failure", err)
	}
	committed, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(committed.Engine.Auction.History) != 1 ||
		committed.Engine.Current != 2 {
		t.Fatalf("timeout move was not committed exactly once: %+v", committed)
	}

	service.Random = fixedRandom{}
	if err = service.RunTurnTimeout(ctx, game.ID, game.TurnNonce); err != nil {
		t.Fatal(err)
	}
	resumed, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(resumed.Engine.Auction.History) != 2 ||
		resumed.Engine.Auction.History[1].Seat != 2 ||
		resumed.Engine.Current != 0 ||
		resumed.TurnDeadline.IsZero() ||
		len(scheduler.jobs) != 1 {
		t.Fatalf("redelivery did not resume safely: game=%+v jobs=%+v",
			resumed, scheduler.jobs)
	}
}

func TestViewExposesDistinctActiveInactivityCloseReason(t *testing.T) {
	now := time.Date(2026, 7, 27, 16, 0, 0, 0, time.UTC)
	game := activeExpiryGame(t, now)
	game.Lifecycle = LifecycleExpired
	game.CloseReason = CloseReasonGameInactivity
	game.ClosedAt = now

	view, err := viewFor(game, game.Players[0].UserID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Lifecycle != LifecycleExpired ||
		view.CloseReason != CloseReasonGameInactivity {
		t.Fatalf("inactivity view lifecycle=%q reason=%q",
			view.Lifecycle, view.CloseReason)
	}
}
