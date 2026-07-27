// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type scheduledActiveGameExpiry struct {
	gameID      string
	expiryNonce int64
	expiresAt   time.Time
}

type recordingActiveGameExpiryScheduler struct {
	jobs []scheduledActiveGameExpiry
}

func (s *recordingActiveGameExpiryScheduler) ScheduleActiveGameExpiry(
	_ context.Context,
	gameID string,
	expiryNonce int64,
	expiresAt time.Time,
) error {
	s.jobs = append(s.jobs, scheduledActiveGameExpiry{
		gameID: gameID, expiryNonce: expiryNonce, expiresAt: expiresAt,
	})
	return nil
}

func TestStartArmsActiveExpiryWithMoveTimerOff(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	game := activeExpiryLobby(now)
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	activeScheduler := new(recordingActiveGameExpiryScheduler)
	turnScheduler := new(fakeTimeoutScheduler)
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Random = fixedRandom{}
	service.ActiveScheduler = activeScheduler
	service.Scheduler = turnScheduler

	if err := service.startReservedGame(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	stored, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.MoveTimeout != 0 || !stored.TurnDeadline.IsZero() || len(turnScheduler.jobs) != 0 {
		t.Fatalf("timer-off game armed a turn move: game=%+v jobs=%+v",
			stored, turnScheduler.jobs)
	}
	if stored.ActiveExpiryNonce != 1 ||
		!stored.ActiveExpiresAt.Equal(now.Add(DefaultActiveGameLifetime)) {
		t.Fatalf("active expiry nonce=%d deadline=%s",
			stored.ActiveExpiryNonce, stored.ActiveExpiresAt)
	}
	if len(activeScheduler.jobs) != 1 ||
		activeScheduler.jobs[0].gameID != game.ID ||
		activeScheduler.jobs[0].expiryNonce != stored.ActiveExpiryNonce ||
		!activeScheduler.jobs[0].expiresAt.Equal(stored.ActiveExpiresAt) {
		t.Fatalf("active expiry jobs = %+v", activeScheduler.jobs)
	}
}

func TestGameplayRefreshesActiveExpiryButPresentationAndRejectedMovesDoNot(t *testing.T) {
	ctx := context.Background()
	startedAt := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	now := startedAt.Add(2 * time.Hour)
	store := NewMemoryStore()
	game := activeExpiryGame(t, startedAt)
	game.ActiveExpiryNonce = 8
	game.ActiveExpiresAt = startedAt.Add(DefaultActiveGameLifetime)
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	activeScheduler := new(recordingActiveGameExpiryScheduler)
	turnScheduler := new(fakeTimeoutScheduler)
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.ActiveScheduler = activeScheduler
	service.Scheduler = turnScheduler

	currentUserID := game.Players[game.Engine.Current].UserID
	if _, err := service.SetHandLayout(ctx, game.ID, currentUserID, HandLayoutTable); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetPlayerMessage(
		ctx, game.ID, currentUserID, 99, 100, LocaleEnglish,
	); err != nil {
		t.Fatal(err)
	}
	afterPresentation, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPresentation.ActiveExpiryNonce != game.ActiveExpiryNonce ||
		!afterPresentation.ActiveExpiresAt.Equal(game.ActiveExpiresAt) {
		t.Fatalf("presentation refreshed active expiry: before=%+v after=%+v",
			game, afterPresentation)
	}

	if _, err = service.Act(
		ctx, game.ID, currentUserID, string(preferans.ActionPass), game.TurnNonce,
	); err != nil {
		t.Fatal(err)
	}
	afterMove, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterMove.ActiveExpiryNonce != game.ActiveExpiryNonce+1 ||
		!afterMove.ActiveExpiresAt.Equal(now.Add(DefaultActiveGameLifetime)) {
		t.Fatalf("gameplay did not refresh expiry: %+v", afterMove)
	}
	if len(activeScheduler.jobs) != 1 ||
		activeScheduler.jobs[0].expiryNonce != afterMove.ActiveExpiryNonce ||
		!activeScheduler.jobs[0].expiresAt.Equal(afterMove.ActiveExpiresAt) {
		t.Fatalf("active expiry jobs = %+v", activeScheduler.jobs)
	}
	if len(turnScheduler.jobs) != 0 || !afterMove.TurnDeadline.IsZero() {
		t.Fatalf("timer-off action armed per-turn auto-move: %+v %+v",
			afterMove, turnScheduler.jobs)
	}

	if _, err = service.Act(
		ctx,
		game.ID,
		currentUserID,
		string(preferans.ActionPass),
		afterMove.TurnNonce,
	); !errors.Is(err, preferans.ErrNotYourTurn) {
		t.Fatalf("rejected move error = %v, want ErrNotYourTurn", err)
	}
	afterRejectedMove, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterRejectedMove.ActiveExpiryNonce != afterMove.ActiveExpiryNonce ||
		!afterRejectedMove.ActiveExpiresAt.Equal(afterMove.ActiveExpiresAt) ||
		len(activeScheduler.jobs) != 1 {
		t.Fatalf("rejected move refreshed expiry: game=%+v jobs=%+v",
			afterRejectedMove, activeScheduler.jobs)
	}
}

func TestActRejectsOldNonceWhenGenericPassBecomesCurrentAgain(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	game := activeExpiryGame(t, now)
	game.TurnNonce = 41
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }

	actingSeat := game.Engine.Current
	actingUserID := game.Players[actingSeat].UserID
	if _, err := service.Act(
		ctx,
		game.ID,
		actingUserID,
		string(preferans.ActionPass),
		41,
	); err != nil {
		t.Fatal(err)
	}
	afterPass, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterPass.TurnNonce != 42 || len(afterPass.Engine.Auction.History) != 1 {
		t.Fatalf("first pass was not committed exactly once: %+v", afterPass)
	}

	// Simulate a later phase/round in which the same player and generic Pass
	// action are current again. The old button still carries nonce 41.
	if _, err = store.Update(ctx, game.ID, func(record *GameRecord) error {
		record.Engine.Current = actingSeat
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Act(
		ctx,
		game.ID,
		actingUserID,
		string(preferans.ActionPass),
		41,
	); !errors.Is(err, ErrStaleAction) {
		t.Fatalf("old pass error = %v, want ErrStaleAction", err)
	}
	afterStale, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterStale.TurnNonce != 42 ||
		len(afterStale.Engine.Auction.History) != 1 {
		t.Fatalf("stale pass mutated game: %+v", afterStale)
	}
}

func TestRobotProgressionRefreshesActiveExpiry(t *testing.T) {
	ctx := context.Background()
	startedAt := time.Date(2026, 7, 20, 12, 0, 0, 0, time.UTC)
	now := startedAt.Add(3 * time.Hour)
	store := NewMemoryStore()
	game := activeExpiryGame(t, startedAt)
	game.ActiveExpiryNonce = 3
	game.ActiveExpiresAt = startedAt.Add(DefaultActiveGameLifetime)
	robotSeat := game.Engine.Current
	game.Players[robotSeat].Kind = PlayerRandom
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.Random = fixedRandom{}

	if err := service.advanceRobots(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	progressed, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(progressed.Engine.Auction.History) != 1 ||
		progressed.Engine.Auction.History[0].Seat != robotSeat ||
		progressed.ActiveExpiryNonce != game.ActiveExpiryNonce+1 ||
		!progressed.ActiveExpiresAt.Equal(now.Add(DefaultActiveGameLifetime)) {
		t.Fatalf("robot progression did not refresh active expiry: %+v", progressed)
	}
}

func TestActiveExpiryClosesSuppressesActionsAndResumesIdempotentRefund(t *testing.T) {
	ctx := context.Background()
	expiresAt := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	game := activeExpiryGame(t, expiresAt.Add(-DefaultActiveGameLifetime))
	game.ActiveExpiryNonce = 4
	game.ActiveExpiresAt = expiresAt
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	wallet := newIdempotentFaultWallet()
	for _, player := range game.Players {
		wallet.balances[player.UserID] = 75
	}
	wallet.failAwardBefore[1] = true
	service := New(store, wallet, nil, nil)
	service.Now = func() time.Time { return expiresAt }

	err := service.RunActiveGameExpiry(
		ctx, game.ID, game.ActiveExpiryNonce, game.ActiveExpiresAt,
	)
	if !errors.Is(err, errInjected) {
		t.Fatalf("first expiry error = %v, want injected refund failure", err)
	}
	pending, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Lifecycle != LifecycleExpired ||
		pending.CloseReason != CloseReasonGameInactivity ||
		pending.ReservationStatus != ReservationRefunding ||
		!pending.ActiveExpiresAt.IsZero() ||
		!pending.TurnDeadline.IsZero() {
		t.Fatalf("pending active expiry = %+v", pending)
	}
	view, err := viewFor(pending, pending.Players[pending.Engine.Current].UserID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.LegalActions) != 0 {
		t.Fatalf("expired game exposes legal actions: %+v", view.LegalActions)
	}
	if _, err = service.Act(
		ctx,
		game.ID,
		pending.Players[pending.Engine.Current].UserID,
		string(preferans.ActionPass),
		pending.TurnNonce,
	); !errors.Is(err, ErrGameClosed) {
		t.Fatalf("expired game action error = %v, want ErrGameClosed", err)
	}

	for delivery := 2; delivery <= 3; delivery++ {
		if err = service.RunActiveGameExpiry(
			ctx, game.ID, game.ActiveExpiryNonce, game.ActiveExpiresAt,
		); err != nil {
			t.Fatalf("expiry delivery %d: %v", delivery, err)
		}
	}
	refunded, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if refunded.ReservationStatus != ReservationRefunded ||
		wallet.awardApplications != len(game.Players) {
		t.Fatalf("refund result game=%+v wallet=%+v", refunded, wallet)
	}
	for _, player := range game.Players {
		if wallet.balances[player.UserID] != 100 {
			t.Fatalf("%s balance=%d, want 100",
				player.UserID, wallet.balances[player.UserID])
		}
	}
}

func TestStaleActiveExpiryCannotCloseAProgressedGame(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	game := activeExpiryGame(t, now.Add(-DefaultActiveGameLifetime))
	game.ActiveExpiryNonce = 10
	game.ActiveExpiresAt = now
	originalSeat := game.Engine.Current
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
			refreshActiveGameExpiry(current, now)
			return nil
		})
		return err
	})
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	scheduler := new(recordingActiveGameExpiryScheduler)
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return now }
	service.ActiveScheduler = scheduler

	if err := service.RunActiveGameExpiry(
		ctx, game.ID, game.ActiveExpiryNonce, game.ActiveExpiresAt,
	); err != nil {
		t.Fatal(err)
	}
	progressed, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if progressed.Lifecycle != LifecycleActive ||
		progressed.CloseReason != "" ||
		len(progressed.Engine.Auction.History) != 1 ||
		progressed.ActiveExpiryNonce != game.ActiveExpiryNonce+1 ||
		!progressed.ActiveExpiresAt.Equal(now.Add(DefaultActiveGameLifetime)) {
		t.Fatalf("progressed game was expired or overwritten: %+v", progressed)
	}
	if len(scheduler.jobs) != 1 ||
		scheduler.jobs[0].expiryNonce != progressed.ActiveExpiryNonce ||
		!scheduler.jobs[0].expiresAt.Equal(progressed.ActiveExpiresAt) {
		t.Fatalf("replacement expiry was not scheduled: %+v", scheduler.jobs)
	}
}

func activeExpiryLobby(now time.Time) GameRecord {
	game := activeExpiryPlayers(now)
	game.ID = "active-expiry-lobby"
	game.Lifecycle = LifecycleLobby
	game.ReservationStatus = ReservationReserved
	game.LobbyExpiresAt = now.Add(time.Hour)
	return game
}

func activeExpiryGame(t *testing.T, now time.Time) GameRecord {
	t.Helper()
	game := activeExpiryPlayers(now)
	game.ID = "active-expiry-game"
	game.Started = true
	game.Lifecycle = LifecycleActive
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	game.Engine = engine
	return game
}

func activeExpiryPlayers(now time.Time) GameRecord {
	return GameRecord{
		HostUserID:         "p0",
		PointsPerCoin:      10,
		StakeCoins:         25,
		IntendedStakeCoins: 25,
		ReservationStatus:  ReservationReserved,
		SettlementStatus:   SettlementNone,
		StakeAttempted:     [3]bool{true, true, true},
		StakeReserved:      [3]bool{true, true, true},
		Players: []Player{
			{
				UserID: "p0", Name: "P0", Kind: PlayerHuman,
				MaxStakeCoins: 25, Ready: true, ChatID: 10, MessageID: 20,
			},
			{
				UserID: "p1", Name: "P1", Kind: PlayerHuman,
				MaxStakeCoins: 25, Ready: true, ChatID: 11, MessageID: 21,
			},
			{
				UserID: "p2", Name: "P2", Kind: PlayerHuman,
				MaxStakeCoins: 25, Ready: true, ChatID: 12, MessageID: 22,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}
