// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

var errInjected = errors.New("injected boundary failure")

type faultStore struct {
	base          Store
	getCalls      int
	updateCalls   int
	failGetsAt    map[int]bool
	failUpdatesAt map[int]bool
}

func (s *faultStore) Create(ctx context.Context, game GameRecord) error {
	return s.base.Create(ctx, game)
}

func (s *faultStore) Get(ctx context.Context, gameID string) (GameRecord, error) {
	s.getCalls++
	if s.failGetsAt[s.getCalls] {
		delete(s.failGetsAt, s.getCalls)
		return GameRecord{}, fmt.Errorf("%w at get %d", errInjected, s.getCalls)
	}
	return s.base.Get(ctx, gameID)
}

func (s *faultStore) Update(
	ctx context.Context,
	gameID string,
	apply func(*GameRecord) error,
) (GameRecord, error) {
	s.updateCalls++
	if s.failUpdatesAt[s.updateCalls] {
		delete(s.failUpdatesAt, s.updateCalls)
		return GameRecord{}, fmt.Errorf("%w at update %d", errInjected, s.updateCalls)
	}
	return s.base.Update(ctx, gameID, apply)
}

type idempotentFaultWallet struct {
	balances          map[string]int
	stakeApplied      map[string]bool
	awardApplied      map[string]bool
	stakeCalls        int
	awardCalls        int
	balanceCalls      int
	stakeApplications int
	awardApplications int
	failStakeBefore   map[int]bool
	failStakeAfter    map[int]bool
	failAwardBefore   map[int]bool
	failAwardAfter    map[int]bool
	failBalanceAt     map[int]bool
}

func newIdempotentFaultWallet() *idempotentFaultWallet {
	return &idempotentFaultWallet{
		balances:        map[string]int{},
		stakeApplied:    map[string]bool{},
		awardApplied:    map[string]bool{},
		failStakeBefore: map[int]bool{},
		failStakeAfter:  map[int]bool{},
		failAwardBefore: map[int]bool{},
		failAwardAfter:  map[int]bool{},
		failBalanceAt:   map[int]bool{},
	}
}

func (w *idempotentFaultWallet) EnsureDailyAllowance(_ context.Context, userID string) error {
	if _, ok := w.balances[userID]; !ok {
		w.balances[userID] = 500
	}
	return nil
}

func (w *idempotentFaultWallet) Balance(_ context.Context, userID string) (int, error) {
	w.balanceCalls++
	if w.failBalanceAt[w.balanceCalls] {
		delete(w.failBalanceAt, w.balanceCalls)
		return 0, errInjected
	}
	return w.balances[userID], nil
}

func (w *idempotentFaultWallet) Stake(
	_ context.Context,
	userID string,
	amount int,
	key string,
) error {
	w.stakeCalls++
	call := w.stakeCalls
	if w.failStakeBefore[call] {
		delete(w.failStakeBefore, call)
		return errInjected
	}
	if !w.stakeApplied[key] {
		w.stakeApplied[key] = true
		w.stakeApplications++
		w.balances[userID] -= amount
	}
	if w.failStakeAfter[call] {
		delete(w.failStakeAfter, call)
		return errInjected
	}
	return nil
}

func (w *idempotentFaultWallet) Award(
	_ context.Context,
	userID string,
	amount int,
	key string,
) error {
	w.awardCalls++
	call := w.awardCalls
	if w.failAwardBefore[call] {
		delete(w.failAwardBefore, call)
		return errInjected
	}
	if !w.awardApplied[key] {
		w.awardApplied[key] = true
		w.awardApplications++
		w.balances[userID] += amount
	}
	if w.failAwardAfter[call] {
		delete(w.failAwardAfter, call)
		return errInjected
	}
	return nil
}

func sagaService(store Store, wallet CoinWallet) *Service {
	service := New(store, wallet, nil, nil)
	service.Random = fixedRandom{}
	service.Now = func() time.Time {
		return time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	}
	return service
}

func readyOneHumanLobby(now time.Time) GameRecord {
	return GameRecord{
		ID:                "saga-game",
		HostUserID:        "human",
		PointsPerCoin:     10,
		Lifecycle:         LifecycleLobby,
		ReservationStatus: ReservationOpen,
		SettlementStatus:  SettlementNone,
		LobbyExpiresAt:    now.Add(time.Hour),
		Players: []Player{
			{
				UserID: "human", Name: "Human", Kind: PlayerHuman,
				MaxStakeCoins: 50, Ready: true, ChatID: 1, MessageID: 1,
			},
			{
				UserID: "robot:1", Name: "Robot 1", Kind: PlayerRandom,
				MaxStakeCoins: 100, Ready: true,
			},
			{
				UserID: "robot:2", Name: "Robot 2", Kind: PlayerRandom,
				MaxStakeCoins: 100, Ready: true,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func createSagaFixture(t *testing.T) (*Service, *faultStore, *idempotentFaultWallet) {
	t.Helper()
	base := NewMemoryStore()
	store := &faultStore{
		base:          base,
		failGetsAt:    map[int]bool{},
		failUpdatesAt: map[int]bool{},
	}
	wallet := newIdempotentFaultWallet()
	wallet.balances["human"] = 500
	service := sagaService(store, wallet)
	if err := store.Create(context.Background(), readyOneHumanLobby(service.Now())); err != nil {
		t.Fatal(err)
	}
	return service, store, wallet
}

func TestReservationIntentStoreFailureHasNoWalletEffect(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failUpdatesAt[1] = true

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	if wallet.stakeCalls != 0 {
		t.Fatalf("wallet stake calls = %d, want 0", wallet.stakeCalls)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if effectiveReservationStatus(game) != ReservationOpen {
		t.Fatalf("reservation status = %s", effectiveReservationStatus(game))
	}
}

func TestReservationStoreReadFailureHasNoWalletEffectAndRetries(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failGetsAt[1] = true

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	if wallet.stakeCalls != 0 || wallet.awardCalls != 0 {
		t.Fatalf("wallet changed after store read failure: %+v", wallet)
	}
	if err = service.RetryReservation(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.stakeApplications != 1 {
		t.Fatalf("stake applications = %d", wallet.stakeApplications)
	}
}

func TestReservationAttemptMarkerFailureHasNoWalletEffect(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failUpdatesAt[2] = true

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	if wallet.stakeCalls != 0 {
		t.Fatalf("wallet stake calls = %d, want 0", wallet.stakeCalls)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if game.ReservationStatus != ReservationReserving || game.StakeAttempted[0] {
		t.Fatalf("game after marker failure = %+v", game)
	}
}

func TestReservationWalletFailureIsVisibleAndResumable(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	wallet.failStakeBefore[1] = true

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if game.ReservationStatus != ReservationReserving ||
		!game.StakeAttempted[0] ||
		game.ReservationError == "" {
		t.Fatalf("pending reservation is not visible: %+v", game)
	}
	if err = service.RetryReservation(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	game, _ = store.Get(context.Background(), "saga-game")
	if !game.Started || game.ReservationStatus != ReservationReserved {
		t.Fatalf("reservation did not resume and auto-start: %+v", game)
	}
	if wallet.stakeApplications != 1 || wallet.balances["human"] != 450 {
		t.Fatalf("wallet applications=%d balance=%d", wallet.stakeApplications, wallet.balances["human"])
	}
}

func TestReservationBalanceFailureHasNoWalletWrite(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	wallet.failBalanceAt[1] = true

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	if wallet.stakeCalls != 0 {
		t.Fatalf("stake calls = %d", wallet.stakeCalls)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if game.ReservationStatus != ReservationReserving || game.ReservationError == "" {
		t.Fatalf("balance failure state = %+v", game)
	}
}

func TestReservationAmbiguousWalletErrorRetriesIdempotently(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	wallet.failStakeAfter[1] = true

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if !game.StakeAttempted[0] || game.StakeReserved[0] {
		t.Fatalf("ambiguous reservation state = %+v", game)
	}
	if err = service.RetryReservation(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.stakeCalls != 2 || wallet.stakeApplications != 1 || wallet.balances["human"] != 450 {
		t.Fatalf("wallet after ambiguous retry = %+v", wallet)
	}
}

func TestReservationProgressStoreFailureRetriesIdempotentDebit(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failUpdatesAt[3] = true // Mark-reserved write, after the wallet debit.

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if !game.StakeAttempted[0] || game.StakeReserved[0] {
		t.Fatalf("ambiguous debit was not durable: %+v", game)
	}
	if err = service.RetryReservation(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.stakeCalls != 2 || wallet.stakeApplications != 1 || wallet.balances["human"] != 450 {
		t.Fatalf(
			"wallet calls=%d applications=%d balance=%d",
			wallet.stakeCalls,
			wallet.stakeApplications,
			wallet.balances["human"],
		)
	}
}

func TestReservationFinalMarkerFailureIsRetryable(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failUpdatesAt[4] = true // Final ReservationReserved write.

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if !game.StakeReserved[0] || game.ReservationStatus != ReservationReserving {
		t.Fatalf("durable reservation progress = %+v", game)
	}
	if err = service.RetryReservation(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.stakeApplications != 1 {
		t.Fatalf("stake applications = %d", wallet.stakeApplications)
	}
}

func TestAutoStartStoreFailureLeavesReservedAndRetryable(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failUpdatesAt[5] = true // Start-game write after reservation completes.

	err := service.RetryReservation(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryReservation() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if game.Started || game.ReservationStatus != ReservationReserved {
		t.Fatalf("reserved game after start failure = %+v", game)
	}
	if err = service.RetryReservation(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	game, _ = store.Get(context.Background(), "saga-game")
	if !game.Started || wallet.stakeApplications != 1 {
		t.Fatalf("auto-start retry game=%+v wallet=%+v", game, wallet)
	}
}

func TestCancelCloseStoreFailureHasNoRefundEffect(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	store.failUpdatesAt[1] = true

	_, err := service.CancelGame(context.Background(), "saga-game", "human")
	if !errors.Is(err, errInjected) {
		t.Fatalf("CancelGame() error = %v", err)
	}
	if wallet.awardCalls != 0 || wallet.stakeCalls != 0 {
		t.Fatalf("wallet changed before durable close: %+v", wallet)
	}
}

func TestCancelCompensatesAmbiguousDebit(t *testing.T) {
	service, store, wallet := createSagaFixture(t)
	game, _ := store.Get(context.Background(), "saga-game")
	game.ReservationStatus = ReservationReserving
	game.IntendedStakeCoins = 50
	game.StakeAttempted[0] = true
	if _, err := store.Update(context.Background(), game.ID, func(current *GameRecord) error {
		*current = game
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store.updateCalls = 0

	// Simulate an earlier debit whose response/progress write was lost.
	key := reservationKey(game.ID, "human")
	wallet.stakeApplied[key] = true
	wallet.stakeApplications = 1
	wallet.balances["human"] = 450

	view, err := service.CancelGame(context.Background(), game.ID, "human")
	if err != nil {
		t.Fatal(err)
	}
	if view.Lifecycle != LifecycleCancelled ||
		view.ReservationStatus != ReservationRefunded {
		t.Fatalf("cancelled view = %+v", view)
	}
	if wallet.balances["human"] != 500 ||
		wallet.stakeApplications != 1 ||
		wallet.awardApplications != 1 {
		t.Fatalf("wallet after compensation = %+v", wallet)
	}
}

type blockingFirstStakeWallet struct {
	*idempotentFaultWallet
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func (w *blockingFirstStakeWallet) Stake(
	ctx context.Context,
	userID string,
	amount int,
	key string,
) error {
	if w.calls.Add(1) == 1 {
		close(w.started)
		select {
		case <-w.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return w.idempotentFaultWallet.Stake(ctx, userID, amount, key)
}

func TestCancelRacingReservationLeavesNetZeroAndRefunded(t *testing.T) {
	base := NewMemoryStore()
	faultWallet := newIdempotentFaultWallet()
	faultWallet.balances["human"] = 500
	wallet := &blockingFirstStakeWallet{
		idempotentFaultWallet: faultWallet,
		started:               make(chan struct{}),
		release:               make(chan struct{}),
	}
	service := sagaService(base, wallet)
	if err := base.Create(context.Background(), readyOneHumanLobby(service.Now())); err != nil {
		t.Fatal(err)
	}

	reservationResult := make(chan error, 1)
	go func() {
		reservationResult <- service.RetryReservation(context.Background(), "saga-game")
	}()
	<-wallet.started

	view, err := service.CancelGame(context.Background(), "saga-game", "human")
	if err != nil {
		t.Fatal(err)
	}
	close(wallet.release)
	if err = <-reservationResult; !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("racing RetryReservation() error = %v", err)
	}
	game, err := base.Get(context.Background(), "saga-game")
	if err != nil {
		t.Fatal(err)
	}
	if view.Lifecycle != LifecycleCancelled ||
		game.ReservationStatus != ReservationRefunded ||
		game.ReservationError != "" ||
		faultWallet.balances["human"] != 500 ||
		faultWallet.stakeApplications != 1 ||
		faultWallet.awardApplications != 1 {
		t.Fatalf("racing cancellation view=%+v game=%+v wallet=%+v", view, game, faultWallet)
	}
}

func closedReservedGame(now time.Time) GameRecord {
	game := readyOneHumanLobby(now)
	game.Lifecycle = LifecycleCancelled
	game.CloseReason = CloseReasonHostCancelled
	game.ClosedAt = now
	game.LobbyExpiresAt = time.Time{}
	game.IntendedStakeCoins = 50
	game.StakeCoins = 50
	game.ReservationStatus = ReservationRefunding
	game.StakeAttempted[0] = true
	game.StakeReserved[0] = true
	return game
}

func createClosedRefundFixture(t *testing.T) (*Service, *faultStore, *idempotentFaultWallet) {
	t.Helper()
	base := NewMemoryStore()
	store := &faultStore{
		base:          base,
		failGetsAt:    map[int]bool{},
		failUpdatesAt: map[int]bool{},
	}
	wallet := newIdempotentFaultWallet()
	wallet.balances["human"] = 450
	wallet.stakeApplied[reservationKey("saga-game", "human")] = true
	wallet.stakeApplications = 1
	service := sagaService(store, wallet)
	if err := store.Create(context.Background(), closedReservedGame(service.Now())); err != nil {
		t.Fatal(err)
	}
	return service, store, wallet
}

func TestRefundWalletFailureLeavesVisiblePendingState(t *testing.T) {
	service, store, wallet := createClosedRefundFixture(t)
	wallet.failAwardBefore[1] = true

	err := service.RetryRefund(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryRefund() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if game.ReservationStatus != ReservationRefunding || game.ReservationError == "" {
		t.Fatalf("refund pending state = %+v", game)
	}
	if err = service.RetryRefund(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.balances["human"] != 500 || wallet.awardApplications != 1 {
		t.Fatalf("wallet after refund retry = %+v", wallet)
	}
}

func TestRefundStoreReadFailureHasNoWalletEffectAndRetries(t *testing.T) {
	service, store, wallet := createClosedRefundFixture(t)
	store.failGetsAt[1] = true

	err := service.RetryRefund(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryRefund() error = %v", err)
	}
	if wallet.awardCalls != 0 {
		t.Fatalf("award calls = %d", wallet.awardCalls)
	}
	if err = service.RetryRefund(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardApplications != 1 {
		t.Fatalf("award applications = %d", wallet.awardApplications)
	}
}

func TestRefundAmbiguousWalletErrorRetriesIdempotently(t *testing.T) {
	service, _, wallet := createClosedRefundFixture(t)
	wallet.failAwardAfter[1] = true

	err := service.RetryRefund(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryRefund() error = %v", err)
	}
	if err = service.RetryRefund(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardCalls != 2 || wallet.awardApplications != 1 || wallet.balances["human"] != 500 {
		t.Fatalf("wallet after ambiguous refund = %+v", wallet)
	}
}

func TestRefundProgressStoreFailureRetriesIdempotentAward(t *testing.T) {
	service, store, wallet := createClosedRefundFixture(t)
	store.failUpdatesAt[1] = true // Mark-refunded write, after Award.

	err := service.RetryRefund(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryRefund() error = %v", err)
	}
	if err = service.RetryRefund(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardCalls != 2 ||
		wallet.awardApplications != 1 ||
		wallet.balances["human"] != 500 {
		t.Fatalf("wallet after progress retry = %+v", wallet)
	}
}

func TestRefundFinalMarkerFailureIsRetryable(t *testing.T) {
	service, store, wallet := createClosedRefundFixture(t)
	store.failUpdatesAt[2] = true // Final ReservationRefunded write.

	err := service.RetryRefund(context.Background(), "saga-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetryRefund() error = %v", err)
	}
	if err = service.RetryRefund(context.Background(), "saga-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardApplications != 1 {
		t.Fatalf("award applications = %d", wallet.awardApplications)
	}
	game, _ := store.Get(context.Background(), "saga-game")
	if game.ReservationStatus != ReservationRefunded {
		t.Fatalf("reservation status = %s", game.ReservationStatus)
	}
}

func TestExpiredLobbyRefundsReservedCoins(t *testing.T) {
	service, store, wallet := createClosedRefundFixture(t)
	game, _ := store.Get(context.Background(), "saga-game")
	game.Lifecycle = LifecycleLobby
	game.CloseReason = ""
	game.ClosedAt = time.Time{}
	game.LobbyExpiresAt = service.Now()
	game.ReservationStatus = ReservationReserved
	if _, err := store.Update(context.Background(), game.ID, func(current *GameRecord) error {
		*current = game
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store.updateCalls = 0

	if err := service.RunLobbyExpiry(context.Background(), game.ID, game.LobbyExpiresAt); err != nil {
		t.Fatal(err)
	}
	if err := service.RunLobbyExpiry(context.Background(), game.ID, game.LobbyExpiresAt); err != nil {
		t.Fatalf("duplicate RunLobbyExpiry() error = %v", err)
	}
	game, _ = store.Get(context.Background(), game.ID)
	if game.Lifecycle != LifecycleExpired ||
		game.ReservationStatus != ReservationRefunded ||
		wallet.balances["human"] != 500 ||
		wallet.awardApplications != 1 {
		t.Fatalf("expired game=%+v wallet=%+v", game, wallet)
	}
}

func TestExpiredLobbyRefundRetryIsVisibleAndWorkerResumable(t *testing.T) {
	service, store, wallet := createClosedRefundFixture(t)
	game, _ := store.Get(context.Background(), "saga-game")
	game.Lifecycle = LifecycleLobby
	game.CloseReason = ""
	game.ClosedAt = time.Time{}
	game.LobbyExpiresAt = service.Now()
	game.ReservationStatus = ReservationReserved
	if _, err := store.Update(context.Background(), game.ID, func(current *GameRecord) error {
		*current = game
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	store.getCalls = 0
	store.updateCalls = 0
	wallet.failAwardBefore[1] = true
	wallet.failAwardBefore[2] = true

	err := service.RunLobbyExpiry(context.Background(), game.ID, game.LobbyExpiresAt)
	if !errors.Is(err, errInjected) {
		t.Fatalf("first RunLobbyExpiry() error = %v", err)
	}
	view, viewErr := service.GetView(context.Background(), game.ID, "human")
	if viewErr != nil {
		t.Fatalf("GetView() hid pending refund: %v", viewErr)
	}
	if view.Lifecycle != LifecycleExpired ||
		view.ReservationStatus != ReservationRefunding ||
		view.EconomyWarning == "" {
		t.Fatalf("pending expiry view = %+v", view)
	}
	if err = service.RunLobbyExpiry(context.Background(), game.ID, game.LobbyExpiresAt); err != nil {
		t.Fatal(err)
	}
	game, _ = store.Get(context.Background(), game.ID)
	if game.ReservationStatus != ReservationRefunded ||
		wallet.balances["human"] != 500 ||
		wallet.awardApplications != 1 {
		t.Fatalf("resumed expiry game=%+v wallet=%+v", game, wallet)
	}
}

func finishedSettlementGame(now time.Time) GameRecord {
	engine := preferans.Game{Phase: preferans.PhaseFinished, PoolTarget: 10}
	engine.Scores[0].Whists[1] = 20
	return GameRecord{
		ID:                 "settlement-game",
		HostUserID:         "human",
		PointsPerCoin:      10,
		Lifecycle:          LifecycleActive,
		ReservationStatus:  ReservationReserved,
		SettlementStatus:   SettlementNone,
		StakeCoins:         50,
		IntendedStakeCoins: 50,
		StakeAttempted:     [3]bool{true, false, false},
		StakeReserved:      [3]bool{true, false, false},
		Started:            true,
		Engine:             engine,
		Players: []Player{
			{
				UserID: "human", Name: "Human", Kind: PlayerHuman,
				MaxStakeCoins: 50, Ready: true,
			},
			{
				UserID: "robot:1", Name: "Robot 1", Kind: PlayerRandom,
				MaxStakeCoins: 100, Ready: true,
			},
			{
				UserID: "robot:2", Name: "Robot 2", Kind: PlayerRandom,
				MaxStakeCoins: 100, Ready: true,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func createSettlementFixture(t *testing.T) (*Service, *faultStore, *idempotentFaultWallet) {
	t.Helper()
	base := NewMemoryStore()
	store := &faultStore{
		base:          base,
		failGetsAt:    map[int]bool{},
		failUpdatesAt: map[int]bool{},
	}
	wallet := newIdempotentFaultWallet()
	wallet.balances["human"] = 450
	service := sagaService(store, wallet)
	if err := store.Create(context.Background(), finishedSettlementGame(service.Now())); err != nil {
		t.Fatal(err)
	}
	return service, store, wallet
}

func TestSettlementWalletFailureLeavesPendingAndRetries(t *testing.T) {
	service, store, wallet := createSettlementFixture(t)
	wallet.failAwardBefore[1] = true

	err := service.RetrySettlement(context.Background(), "settlement-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetrySettlement() error = %v", err)
	}
	game, _ := store.Get(context.Background(), "settlement-game")
	if game.SettlementStatus != SettlementPending ||
		game.SettlementError == "" ||
		game.Settled {
		t.Fatalf("pending settlement = %+v", game)
	}
	if err = service.RetrySettlement(context.Background(), "settlement-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardApplications != 1 {
		t.Fatalf("award applications = %d", wallet.awardApplications)
	}
}

func TestSettlementStoreReadFailureHasNoWalletEffectAndRetries(t *testing.T) {
	service, store, wallet := createSettlementFixture(t)
	store.failGetsAt[1] = true

	err := service.RetrySettlement(context.Background(), "settlement-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetrySettlement() error = %v", err)
	}
	if wallet.awardCalls != 0 {
		t.Fatalf("award calls = %d", wallet.awardCalls)
	}
	if err = service.RetrySettlement(context.Background(), "settlement-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardApplications != 1 {
		t.Fatalf("award applications = %d", wallet.awardApplications)
	}
}

func TestSettlementAmbiguousWalletErrorRetriesIdempotently(t *testing.T) {
	service, _, wallet := createSettlementFixture(t)
	wallet.failAwardAfter[1] = true

	err := service.RetrySettlement(context.Background(), "settlement-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetrySettlement() error = %v", err)
	}
	if err = service.RetrySettlement(context.Background(), "settlement-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardCalls != 2 || wallet.awardApplications != 1 {
		t.Fatalf("wallet after ambiguous settlement = %+v", wallet)
	}
}

func TestSettlementProgressStoreFailureRetriesIdempotentAward(t *testing.T) {
	service, store, wallet := createSettlementFixture(t)
	store.failUpdatesAt[2] = true // Mark-payout write, after Award.

	err := service.RetrySettlement(context.Background(), "settlement-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetrySettlement() error = %v", err)
	}
	if err = service.RetrySettlement(context.Background(), "settlement-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardCalls != 2 || wallet.awardApplications != 1 {
		t.Fatalf("wallet after settlement retry = %+v", wallet)
	}
}

func TestSettlementFinalMarkerFailureIsRetryable(t *testing.T) {
	service, store, wallet := createSettlementFixture(t)
	store.failUpdatesAt[3] = true // Final SettlementSettled write.

	err := service.RetrySettlement(context.Background(), "settlement-game")
	if !errors.Is(err, errInjected) {
		t.Fatalf("RetrySettlement() error = %v", err)
	}
	if err = service.RetrySettlement(context.Background(), "settlement-game"); err != nil {
		t.Fatal(err)
	}
	if wallet.awardApplications != 1 {
		t.Fatalf("award applications = %d", wallet.awardApplications)
	}
	game, _ := store.Get(context.Background(), "settlement-game")
	if !game.Settled || game.SettlementStatus != SettlementSettled {
		t.Fatalf("settlement state = %+v", game)
	}
}

type transportFailingAI struct {
	calls int
}

func (a *transportFailingAI) Complete(context.Context, AIRequest) (string, error) {
	a.calls++
	return "", context.DeadlineExceeded
}

type contextBlockingAI struct {
	calls int
}

func (a *contextBlockingAI) Complete(ctx context.Context, _ AIRequest) (string, error) {
	a.calls++
	<-ctx.Done()
	return "", ctx.Err()
}

func TestAITransportFailuresFallBackToLegalMove(t *testing.T) {
	ai := new(transportFailingAI)
	service := sagaService(NewMemoryStore(), newIdempotentFaultWallet())
	service.AI = ai
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	record := GameRecord{
		ID: "ai-game", HostUserID: "host", Started: true, Engine: engine, PointsPerCoin: 10,
		Players: []Player{
			{UserID: "robot:haiku", Kind: PlayerAI, AIModel: ModelHaiku, MaxStakeCoins: 100},
			{UserID: "human", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "robot:random", Kind: PlayerRandom, MaxStakeCoins: 100},
		},
	}
	action, warning, err := service.chooseAIAction(context.Background(), record, engine.Current)
	if err != nil {
		t.Fatal(err)
	}
	if err = engine.ValidateAction(engine.Current, action); err != nil {
		t.Fatalf("fallback action is illegal: %v", err)
	}
	if ai.calls != maxAIValidationAttempts || warning.Empty() {
		t.Fatalf("AI calls=%d warning=%+v", ai.calls, warning)
	}
	if warning.Code != AIWarningTransportFailures ||
		warning.Model != ModelHaiku ||
		warning.Attempts != maxAIValidationAttempts ||
		warning.TransportFailures != maxAIValidationAttempts {
		t.Fatalf("structured transport warning = %+v", warning)
	}
}

func TestAIHungRequestsAreBoundedAndFallBackToLegalMove(t *testing.T) {
	ai := new(contextBlockingAI)
	service := sagaService(NewMemoryStore(), newIdempotentFaultWallet())
	service.AI = ai
	service.AIAttemptTimeout = time.Millisecond
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	record := GameRecord{
		ID: "ai-game", HostUserID: "host", Started: true, Engine: engine, PointsPerCoin: 10,
		Players: []Player{
			{UserID: "robot:haiku", Kind: PlayerAI, AIModel: ModelHaiku, MaxStakeCoins: 100},
			{UserID: "human", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "robot:random", Kind: PlayerRandom, MaxStakeCoins: 100},
		},
	}
	action, warning, err := service.chooseAIAction(context.Background(), record, engine.Current)
	if err != nil {
		t.Fatal(err)
	}
	if err = engine.ValidateAction(engine.Current, action); err != nil {
		t.Fatalf("fallback action is illegal: %v", err)
	}
	if ai.calls != maxAIValidationAttempts || warning.Empty() {
		t.Fatalf("AI calls=%d warning=%+v", ai.calls, warning)
	}
	if warning.Code != AIWarningTransportFailures ||
		warning.Model != ModelHaiku ||
		warning.Attempts != maxAIValidationAttempts ||
		warning.TransportFailures != maxAIValidationAttempts {
		t.Fatalf("structured timeout warning = %+v", warning)
	}
}

type recordingLobbyScheduler struct {
	gameID    string
	expiresAt time.Time
	err       error
	calls     int
}

func (s *recordingLobbyScheduler) ScheduleLobbyExpiry(
	_ context.Context,
	gameID string,
	expiresAt time.Time,
) error {
	s.calls++
	s.gameID = gameID
	s.expiresAt = expiresAt
	return s.err
}

func TestReservationRequiresAndRetriesShortenedLobbyExpiryBeforeDebit(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	wallet := newIdempotentFaultWallet()
	service := sagaService(store, wallet)
	game := readyOneHumanLobby(service.Now())
	wallet.balances["human"] = 500
	if err := store.Create(ctx, game); err != nil {
		t.Fatal(err)
	}
	scheduler := &recordingLobbyScheduler{err: errInjected}
	service.LobbyScheduler = scheduler

	if err := service.RetryReservation(ctx, game.ID); !errors.Is(err, errInjected) {
		t.Fatalf("reservation scheduling error = %v, want injected failure", err)
	}
	pending, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if pending.ReservationStatus != ReservationReserving ||
		pending.LobbyExpiresAt.IsZero() ||
		pending.LobbyExpiresAt.Sub(service.Now()) != ReservedLobbyLifetime {
		t.Fatalf("shortened reservation lease = %+v", pending)
	}
	if wallet.stakeCalls != 0 || anyStakeAttempted(pending.StakeAttempted) {
		t.Fatalf("wallet touched before durable shortened expiry: calls=%d attempted=%v",
			wallet.stakeCalls, pending.StakeAttempted)
	}

	scheduler.err = nil
	if err = service.RetryReservation(ctx, game.ID); err != nil {
		t.Fatal(err)
	}
	started, err := store.Get(ctx, game.ID)
	if err != nil {
		t.Fatal(err)
	}
	if scheduler.calls != 2 || wallet.stakeApplications != 1 ||
		!started.Started || started.ReservationStatus != ReservationReserved {
		t.Fatalf("resumed reservation game=%+v scheduler=%+v wallet=%+v",
			started, scheduler, wallet)
	}
}

func TestStaleLobbyExpiryRepairsCurrentLeaseOrExecutesItWhenDue(t *testing.T) {
	t.Run("repairs current future lease", func(t *testing.T) {
		ctx := context.Background()
		store := NewMemoryStore()
		service := sagaService(store, newIdempotentFaultWallet())
		game := readyOneHumanLobby(service.Now())
		game.ID = "stale-future"
		game.ReservationStatus = ReservationReserving
		game.IntendedStakeCoins = 50
		game.LobbyExpiresAt = service.Now().Add(ReservedLobbyLifetime)
		if err := store.Create(ctx, game); err != nil {
			t.Fatal(err)
		}
		scheduler := new(recordingLobbyScheduler)
		service.LobbyScheduler = scheduler

		if err := service.RunLobbyExpiry(
			ctx,
			game.ID,
			service.Now().Add(DefaultLobbyLifetime),
		); err != nil {
			t.Fatal(err)
		}
		if scheduler.calls != 1 ||
			scheduler.gameID != game.ID ||
			!scheduler.expiresAt.Equal(game.LobbyExpiresAt) {
			t.Fatalf("stale worker did not repair current lease: %+v", scheduler)
		}
	})

	t.Run("executes current due lease", func(t *testing.T) {
		ctx := context.Background()
		store := NewMemoryStore()
		service := sagaService(store, newIdempotentFaultWallet())
		game := readyOneHumanLobby(service.Now())
		game.ID = "stale-due"
		game.ReservationStatus = ReservationReserving
		game.IntendedStakeCoins = 50
		game.LobbyExpiresAt = service.Now()
		if err := store.Create(ctx, game); err != nil {
			t.Fatal(err)
		}

		if err := service.RunLobbyExpiry(
			ctx,
			game.ID,
			service.Now().Add(DefaultLobbyLifetime),
		); err != nil {
			t.Fatal(err)
		}
		expired, err := store.Get(ctx, game.ID)
		if err != nil {
			t.Fatal(err)
		}
		if expired.Lifecycle != LifecycleExpired ||
			expired.CloseReason != CloseReasonLobbyExpired ||
			expired.ReservationStatus != ReservationRefunded {
			t.Fatalf("stale worker did not execute due current lease: %+v", expired)
		}
	})
}

func TestCreateGameSchedulesDurableLobbyExpiry(t *testing.T) {
	store := NewMemoryStore()
	wallet := newIdempotentFaultWallet()
	service := sagaService(store, wallet)
	scheduler := new(recordingLobbyScheduler)
	service.LobbyScheduler = scheduler

	view, err := service.CreateGame(
		context.Background(),
		Player{UserID: "human", Name: "Human"},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if scheduler.gameID != view.GameID ||
		scheduler.expiresAt.IsZero() ||
		!scheduler.expiresAt.Equal(view.LobbyExpiresAt) {
		t.Fatalf("scheduled expiry = %+v, view = %+v", scheduler, view)
	}
}

func TestExpiryScheduleFailureIsVisibleButDoesNotLoseLobby(t *testing.T) {
	store := NewMemoryStore()
	wallet := newIdempotentFaultWallet()
	service := sagaService(store, wallet)
	service.LobbyScheduler = &recordingLobbyScheduler{err: errInjected}

	created, err := service.CreateGame(
		context.Background(),
		Player{UserID: "human", Name: "Human"},
		10,
	)
	if err != nil {
		t.Fatal(err)
	}
	if created.EconomyWarning == "" {
		t.Fatalf("created view does not expose scheduler failure: %+v", created)
	}
	view, err := service.GetView(context.Background(), created.GameID, "human")
	if err != nil {
		t.Fatal(err)
	}
	if view.EconomyWarning == "" || view.Lifecycle != LifecycleLobby {
		t.Fatalf("view after scheduler failure = %+v", view)
	}
}
