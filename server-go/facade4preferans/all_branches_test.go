// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type mockAIClient struct {
	response string
	err      error
}

func (m *mockAIClient) Complete(ctx context.Context, req AIRequest) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	if m.response != "" {
		return m.response, nil
	}
	return `{"action":"pass"}`, nil
}

type mockInviteService struct {
	onResolveForOwner func(ctx context.Context, inviteID, owner string) (InviteShare, error)
}

func (m *mockInviteService) Mint(ctx context.Context, gameID, hostUserID string) (Invite, error) {
	return Invite{ID: "inv1", Token: "tok"}, nil
}

func (m *mockInviteService) Resolve(ctx context.Context, inviteID, token string) (string, error) {
	return "g_ai_nil", nil
}

func (m *mockInviteService) ResolveForOwner(ctx context.Context, inviteID, owner string) (InviteShare, error) {
	if m.onResolveForOwner != nil {
		return m.onResolveForOwner(ctx, inviteID, owner)
	}
	return InviteShare{GameID: "g_ai_nil"}, nil
}

func (m *mockInviteService) Accept(ctx context.Context, inviteID, token, userID string) error {
	return nil
}

type mockScheduler struct {
	onScheduleActiveGameExpiry func(ctx context.Context, gameID string, nonce int64, due time.Time) error
}

func (m *mockScheduler) ScheduleLobbyExpiry(ctx context.Context, gameID string, due time.Time) error {
	return nil
}

func (m *mockScheduler) ScheduleActiveGameExpiry(ctx context.Context, gameID string, nonce int64, due time.Time) error {
	if m.onScheduleActiveGameExpiry != nil {
		return m.onScheduleActiveGameExpiry(ctx, gameID, nonce, due)
	}
	return nil
}

func (m *mockScheduler) ScheduleTurnTimeout(ctx context.Context, gameID string, nonce int64, due time.Time) error {
	return nil
}

type mockRandom struct {
	err error
}

func (m *mockRandom) Intn(n int) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	return 0, nil
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) {
	return 0, errors.New("read error")
}

func TestCryptoSourceAndNewGameID_Error(t *testing.T) {
	old := randReader
	defer func() { randReader = old }()
	randReader = errReader{}

	_, err := (cryptoSource{}).Intn(10)
	require.Error(t, err)

	_ = newGameID()
}

type testMockStore struct {
	*MemoryStore
	onCreate func(ctx context.Context, game GameRecord) error
	onGet    func(ctx context.Context, gameID string) (GameRecord, error)
	onUpdate func(ctx context.Context, gameID string, apply func(*GameRecord) error) (GameRecord, error)
}

func (m *testMockStore) Create(ctx context.Context, game GameRecord) error {
	if m.onCreate != nil {
		return m.onCreate(ctx, game)
	}
	return m.MemoryStore.Create(ctx, game)
}

func (m *testMockStore) Get(ctx context.Context, gameID string) (GameRecord, error) {
	if m.onGet != nil {
		return m.onGet(ctx, gameID)
	}
	return m.MemoryStore.Get(ctx, gameID)
}

func (m *testMockStore) Update(ctx context.Context, gameID string, apply func(*GameRecord) error) (GameRecord, error) {
	if m.onUpdate != nil {
		return m.onUpdate(ctx, gameID, apply)
	}
	return m.MemoryStore.Update(ctx, gameID, apply)
}

type testMockWallet struct {
	onDaily   func(ctx context.Context, userID string) error
	onBalance func(ctx context.Context, userID string) (int, error)
	onStake   func(ctx context.Context, userID string, amount int, idemKey string) error
	onAward   func(ctx context.Context, userID string, amount int, idemKey string) error
}

func (w *testMockWallet) EnsureDailyAllowance(ctx context.Context, userID string) error {
	if w.onDaily != nil {
		return w.onDaily(ctx, userID)
	}
	return nil
}

func (w *testMockWallet) Balance(ctx context.Context, userID string) (int, error) {
	if w.onBalance != nil {
		return w.onBalance(ctx, userID)
	}
	return 1000, nil
}

func (w *testMockWallet) Stake(ctx context.Context, userID string, amount int, idemKey string) error {
	if w.onStake != nil {
		return w.onStake(ctx, userID, amount, idemKey)
	}
	return nil
}

func (w *testMockWallet) Award(ctx context.Context, userID string, amount int, idemKey string) error {
	if w.onAward != nil {
		return w.onAward(ctx, userID, amount, idemKey)
	}
	return nil
}

type testMockInvites struct {
	onMint            func(ctx context.Context, gameID, ownerUserID string) (Invite, error)
	onResolve         func(ctx context.Context, inviteID, token string) (string, error)
	onResolveForOwner func(ctx context.Context, inviteID, ownerUserID string) (InviteShare, error)
	onAccept          func(ctx context.Context, inviteID, token, userID string) error
}

func (i *testMockInvites) Mint(ctx context.Context, gameID, ownerUserID string) (Invite, error) {
	if i.onMint != nil {
		return i.onMint(ctx, gameID, ownerUserID)
	}
	return Invite{ID: "inv1", Token: "tok1"}, nil
}

func (i *testMockInvites) Resolve(ctx context.Context, inviteID, token string) (string, error) {
	if i.onResolve != nil {
		return i.onResolve(ctx, inviteID, token)
	}
	return "g1", nil
}

func (i *testMockInvites) ResolveForOwner(ctx context.Context, inviteID, ownerUserID string) (InviteShare, error) {
	if i.onResolveForOwner != nil {
		return i.onResolveForOwner(ctx, inviteID, ownerUserID)
	}
	return InviteShare{Invite: Invite{ID: inviteID, Token: "tok1"}, GameID: "g1"}, nil
}

func (i *testMockInvites) Accept(ctx context.Context, inviteID, token, userID string) error {
	if i.onAccept != nil {
		return i.onAccept(ctx, inviteID, token, userID)
	}
	return nil
}

type testMockTimeoutScheduler struct {
	onSchedule func(ctx context.Context, gameID string, turnNonce int64, dueAt time.Time) error
}

func (s *testMockTimeoutScheduler) ScheduleTurnTimeout(ctx context.Context, gameID string, turnNonce int64, dueAt time.Time) error {
	if s.onSchedule != nil {
		return s.onSchedule(ctx, gameID, turnNonce, dueAt)
	}
	return nil
}

type testMockLobbyScheduler struct {
	onSchedule func(ctx context.Context, gameID string, lobbyExpiresAt time.Time) error
}

func (s *testMockLobbyScheduler) ScheduleLobbyExpiry(ctx context.Context, gameID string, lobbyExpiresAt time.Time) error {
	if s.onSchedule != nil {
		return s.onSchedule(ctx, gameID, lobbyExpiresAt)
	}
	return nil
}

type testMockActiveScheduler struct {
	onSchedule func(ctx context.Context, gameID string, expiryNonce int64, expiresAt time.Time) error
}

func (s *testMockActiveScheduler) ScheduleActiveGameExpiry(ctx context.Context, gameID string, expiryNonce int64, expiresAt time.Time) error {
	if s.onSchedule != nil {
		return s.onSchedule(ctx, gameID, expiryNonce, expiresAt)
	}
	return nil
}

func TestStoreAndWalletErrors_Service(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	wallet := &testMockWallet{}
	invites := &testMockInvites{}
	service := New(store, wallet, invites, nil)
	service.Random = fixedRandom{}
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	host := Player{UserID: "h", Name: "Host", HandLayout: HandLayoutBySuit}

	// CreateGame Daily error
	wallet.onDaily = func(ctx context.Context, userID string) error {
		return errors.New("daily allowance failed")
	}
	_, err := service.CreateGame(ctx, host, 10)
	assert.ErrorContains(t, err, "daily allowance failed")
	wallet.onDaily = nil

	// CreateGame Store.Create error
	store.onCreate = func(ctx context.Context, game GameRecord) error {
		return errors.New("store create err")
	}
	_, err = service.CreateGame(ctx, host, 10)
	assert.ErrorContains(t, err, "store create err")
	store.onCreate = nil

	// Create clean game
	view, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)
	gameID := view.GameID

	// SetPointsPerCoin Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.SetPointsPerCoin(ctx, gameID, host.UserID, 20)
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// SetTimer Store.Update error
	service.Scheduler = &testMockTimeoutScheduler{}
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.SetTimer(ctx, gameID, host.UserID, 30, AWOLRandom)
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// MintInvite Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	_, err = service.MintInvite(ctx, gameID, host.UserID)
	assert.ErrorContains(t, err, "get err")
	store.onGet = nil

	// MintInvite invites.Mint error
	invites.onMint = func(ctx context.Context, gID, owner string) (Invite, error) {
		return Invite{}, errors.New("mint err")
	}
	_, err = service.MintInvite(ctx, gameID, host.UserID)
	assert.ErrorContains(t, err, "mint err")
	invites.onMint = nil

	// MintInvite Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.MintInvite(ctx, gameID, host.UserID)
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// JoinInvite invites.Resolve error
	invites.onResolve = func(ctx context.Context, invID, token string) (string, error) {
		return "", errors.New("resolve err")
	}
	_, err = service.JoinInvite(ctx, "inv1", "tok1", Player{UserID: "p2"})
	assert.ErrorContains(t, err, "resolve err")
	invites.onResolve = nil

	// JoinInvite daily error
	invites.onResolve = func(ctx context.Context, invID, token string) (string, error) {
		return gameID, nil
	}
	wallet.onDaily = func(ctx context.Context, userID string) error {
		return errors.New("join daily err")
	}
	_, err = service.JoinInvite(ctx, "inv1", "tok1", Player{UserID: "p2"})
	assert.ErrorContains(t, err, "join daily err")
	wallet.onDaily = nil

	// JoinInvite invites.Accept error
	invites.onAccept = func(ctx context.Context, invID, token, userID string) error {
		return errors.New("accept err")
	}
	_, err = service.JoinInvite(ctx, "inv1", "tok1", Player{UserID: "p2"})
	assert.ErrorContains(t, err, "accept err")
	invites.onAccept = nil
	invites.onResolve = nil

	// ResolveInviteShare Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	_, _, err = service.ResolveInviteShare(ctx, "inv1", host.UserID)
	assert.ErrorContains(t, err, "get err")
	store.onGet = nil

	// ResolveInviteShare lobby full
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{
			ID:         id,
			HostUserID: host.UserID,
			Lifecycle:  LifecycleLobby,
			Players:    make([]Player, preferans.PlayerCount),
		}, nil
	}
	_, _, err = service.ResolveInviteShare(ctx, "inv1", host.UserID)
	assert.ErrorIs(t, err, ErrLobbyFull)
	store.onGet = nil

	// RegisterInviteInlineMessage Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.RegisterInviteInlineMessage(ctx, "inv1", host.UserID, "msg1", "en")
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// SetPlayerMessage Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.SetPlayerMessage(ctx, gameID, host.UserID, 1, 1, "en")
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// SetHandLayout Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.SetHandLayout(ctx, gameID, host.UserID, HandLayoutBySuit)
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// StartGame Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	_, err = service.StartGame(ctx, gameID, host.UserID)
	assert.ErrorContains(t, err, "get err")
	store.onGet = nil

	// StartGame closed lobby
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{
			ID:         id,
			HostUserID: host.UserID,
			Lifecycle:  LifecycleCancelled,
		}, nil
	}
	_, err = service.StartGame(ctx, gameID, host.UserID)
	assert.ErrorIs(t, err, ErrGameClosed)
	store.onGet = nil
}

func TestStoreAndWalletErrors_StakesAndLifecycle(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	wallet := &testMockWallet{}
	service := New(store, wallet, nil, nil)
	service.Random = fixedRandom{}
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	host := Player{UserID: "h", Name: "Host", HandLayout: HandLayoutBySuit, Kind: PlayerHuman, ChatID: 1, MessageID: 1}
	view, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)
	gameID := view.GameID

	// SetPlayerStake wallet.Balance error
	wallet.onBalance = func(ctx context.Context, userID string) (int, error) {
		return 0, errors.New("balance err")
	}
	_, err = service.SetPlayerStake(ctx, gameID, host.UserID, 20)
	assert.ErrorContains(t, err, "balance err")
	wallet.onBalance = nil

	// SetPlayerStake Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.SetPlayerStake(ctx, gameID, host.UserID, 20)
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// SetReady Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	_, err = service.SetReady(ctx, gameID, host.UserID, true)
	assert.ErrorContains(t, err, "update err")
	store.onUpdate = nil

	// RetryReservation Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.RetryReservation(ctx, gameID), "get err")
	store.onGet = nil

	// RetryRefund Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.RetryRefund(ctx, gameID), "get err")
	store.onGet = nil

	// setReservationError Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	service.setReservationError(ctx, gameID, "some err")
	store.onUpdate = nil

	// CancelGame Store.Get error after close
	recCancel := GameRecord{
		ID:         "g_cancel_test",
		HostUserID: "h",
		Lifecycle:  LifecycleLobby,
	}
	require.NoError(t, store.Create(ctx, recCancel))
	getCalls := 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCalls++
		if getCalls >= 2 {
			return GameRecord{}, errors.New("get err")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	_, err = service.CancelGame(ctx, "g_cancel_test", "h")
	assert.ErrorContains(t, err, "get err")
	store.onGet = nil
}

func TestStoreAndWalletErrors_RobotsAndTimer(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	wallet := &testMockWallet{}
	service := New(store, wallet, nil, nil)
	service.Random = fixedRandom{}
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)

	rec := GameRecord{
		ID:        "g_robots_test",
		Started:   true,
		Lifecycle: LifecycleActive,
		Engine:    game,
		Players: []Player{
			{UserID: "bot0", Kind: PlayerRandom},
			{UserID: "bot1", Kind: PlayerRandom},
			{UserID: "bot2", Kind: PlayerRandom},
		},
	}
	require.NoError(t, store.Create(ctx, rec))

	// advanceRobots Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.advanceRobots(ctx, "g_robots_test"), "get err")
	store.onGet = nil

	// advanceRobots Store.Update error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	assert.ErrorContains(t, service.advanceRobots(ctx, "g_robots_test"), "update err")
	store.onUpdate = nil

	// RetrySettlement Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.RetrySettlement(ctx, "g_robots_test"), "get err")
	store.onGet = nil

	// RetrySettlement Store.Update error
	gameFin := game
	gameFin.Phase = preferans.PhaseFinished
	recFin := GameRecord{
		ID:            "g_settle_err",
		Started:       true,
		Lifecycle:     LifecycleFinished,
		StakeCoins:    10,
		StakeReserved: [3]bool{true, true, true},
		Engine:        gameFin,
		Players: []Player{
			{UserID: "p0", Kind: PlayerHuman, Name: "P0"},
			{UserID: "p1", Kind: PlayerHuman, Name: "P1"},
			{UserID: "p2", Kind: PlayerHuman, Name: "P2"},
		},
	}
	require.NoError(t, store.Create(ctx, recFin))

	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	assert.ErrorContains(t, service.RetrySettlement(ctx, "g_settle_err"), "update err")
	store.onUpdate = nil

	// RetrySettlement wallet.Award error
	wallet.onAward = func(ctx context.Context, userID string, amount int, idemKey string) error {
		return errors.New("award err")
	}
	assert.ErrorContains(t, service.RetrySettlement(ctx, "g_settle_err"), "award err")
	wallet.onAward = nil

	// armTurnTimer scheduler error
	sched := &testMockTimeoutScheduler{
		onSchedule: func(ctx context.Context, gameID string, turnNonce int64, dueAt time.Time) error {
			return errors.New("sched err")
		},
	}
	service.Scheduler = sched
	recArm := GameRecord{
		ID:          "g_arm_err",
		Started:     true,
		Lifecycle:   LifecycleActive,
		MoveTimeout: 30,
		Engine:      game,
		Players: []Player{
			{UserID: "p0", Kind: PlayerHuman},
			{UserID: "p1", Kind: PlayerHuman},
			{UserID: "p2", Kind: PlayerHuman},
		},
	}
	require.NoError(t, store.Create(ctx, recArm))
	assert.ErrorContains(t, service.armTurnTimer(ctx, "g_arm_err"), "sched err")

	// RunTurnTimeout Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.RunTurnTimeout(ctx, "g_arm_err", 0), "get err")
	store.onGet = nil

	// RunTurnTimeout scheduler error when early
	recArm.TurnDeadline = now.Add(time.Minute)
	recArm.TurnNonce = 2
	_, err = store.Update(ctx, "g_arm_err", func(g *GameRecord) error {
		g.TurnDeadline = now.Add(time.Minute)
		g.TurnNonce = 2
		return nil
	})
	require.NoError(t, err)
	assert.ErrorContains(t, service.RunTurnTimeout(ctx, "g_arm_err", 2), "reschedule early preferans turn timeout")
}

func TestResumeGameExtraErrors(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	service.Now = func() time.Time { return time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC) }

	rec := GameRecord{
		ID:        "g_res_err",
		Started:   true,
		Lifecycle: LifecycleActive,
		Players: []Player{
			{UserID: "p0", Kind: PlayerHuman},
		},
	}
	require.NoError(t, store.Create(ctx, rec))

	// Second Store.Get error in ResumeGame
	getCalls := 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCalls++
		if getCalls == 2 {
			return GameRecord{}, errors.New("second get err")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.ErrorContains(t, service.ResumeGame(ctx, "g_res_err"), "second get err")
	store.onGet = nil

	// ActiveScheduler error in ResumeGame
	activeSched := &testMockActiveScheduler{
		onSchedule: func(ctx context.Context, gameID string, expiryNonce int64, expiresAt time.Time) error {
			return errors.New("active sched err")
		},
	}
	service.ActiveScheduler = activeSched
	rec.ActiveExpiresAt = time.Date(2026, 7, 27, 14, 0, 0, 0, time.UTC)
	_, err := store.Update(ctx, "g_res_err", func(g *GameRecord) error {
		g.ActiveExpiresAt = time.Date(2026, 7, 27, 14, 0, 0, 0, time.UTC)
		return nil
	})
	require.NoError(t, err)
	assert.ErrorContains(t, service.ResumeGame(ctx, "g_res_err"), "active sched err")

	// ResumeGame: error at line 52 (get after advanceRobots)
	getCalls = 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCalls++
		if getCalls == 4 {
			return GameRecord{}, errors.New("post advance get err")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.ErrorContains(t, service.ResumeGame(ctx, "g_res_err"), "post advance get err")
	store.onGet = nil

	// ResumeGame: line 55 (lifecycle not active after advanceRobots)
	getCalls = 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCalls++
		if getCalls == 4 {
			g, _ := store.MemoryStore.Get(ctx, id)
			g.Lifecycle = LifecycleCancelled
			return g, nil
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.NoError(t, service.ResumeGame(ctx, "g_res_err"))
	store.onGet = nil

	// ResumeGame: line 60 (PhaseFinished after advanceRobots)
	getCalls = 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCalls++
		if getCalls == 4 {
			g, _ := store.MemoryStore.Get(ctx, id)
			g.Engine.Phase = preferans.PhaseFinished
			return g, nil
		}
		return store.MemoryStore.Get(ctx, id)
	}
	_ = service.ResumeGame(ctx, "g_res_err")
	store.onGet = nil
}

func TestLifecycleRemainingBranches(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	wallet := &testMockWallet{}
	service := New(store, wallet, nil, nil)
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	// RunLobbyExpiry Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.RunLobbyExpiry(ctx, "g1", now), "get err")
	store.onGet = nil

	// RunLobbyExpiry expiry mismatch -> calls scheduleLobbyExpiry
	lobbySched := &testMockLobbyScheduler{}
	service.LobbyScheduler = lobbySched
	recLobby := GameRecord{
		ID:             "g_lob_sched",
		Lifecycle:      LifecycleLobby,
		LobbyExpiresAt: now.Add(time.Hour),
	}
	require.NoError(t, store.Create(ctx, recLobby))
	assert.NoError(t, service.RunLobbyExpiry(ctx, "g_lob_sched", now.Add(2*time.Hour)))

	// RunActiveGameExpiry Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.RunActiveGameExpiry(ctx, "g1", 1, now), "get err")
	store.onGet = nil

	// expireActiveGame Store.Update error
	recActive := GameRecord{
		ID:                "g_exp_upd_err",
		Started:           true,
		Lifecycle:         LifecycleActive,
		ActiveExpiresAt:   now.Add(-time.Hour),
		ActiveExpiryNonce: 1,
	}
	require.NoError(t, store.Create(ctx, recActive))
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update err")
	}
	assert.ErrorContains(t, service.expireActiveGame(ctx, recActive), "update err")
	store.onUpdate = nil

	// expireGame closeLobby error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("close err")
	}
	assert.ErrorContains(t, service.expireGame(ctx, recLobby), "close err")
	store.onUpdate = nil

	// CancelGame with refund error
	recCancelRefundErr := GameRecord{
		ID:                "g_cancel_ref_err",
		HostUserID:        "h",
		Lifecycle:         LifecycleLobby,
		StakeCoins:        10,
		StakeReserved:     [3]bool{true, false, false},
		ReservationStatus: ReservationRefunding,
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman, Name: "Host"},
		},
	}
	require.NoError(t, store.Create(ctx, recCancelRefundErr))
	wallet.onAward = func(ctx context.Context, userID string, amount int, idemKey string) error {
		return errors.New("refund award err")
	}
	_, err := service.CancelGame(ctx, "g_cancel_ref_err", "h")
	assert.ErrorContains(t, err, "refund award err")
	wallet.onAward = nil

	// RetryRefund with ambiguous reservation attempt debit failure
	recRefAmb := GameRecord{
		ID:                "g_ref_amb",
		Lifecycle:         LifecycleCancelled,
		ReservationStatus: ReservationRefunding,
		StakeCoins:        10,
		StakeAttempted:    [3]bool{true, false, false},
		StakeReserved:     [3]bool{false, false, false},
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman, Name: "Host"},
		},
	}
	require.NoError(t, store.Create(ctx, recRefAmb))
	wallet.onStake = func(ctx context.Context, userID string, amount int, idemKey string) error {
		return errors.New("amb stake err")
	}
	assert.ErrorContains(t, service.RetryRefund(ctx, "g_ref_amb"), "amb stake err")
	wallet.onStake = nil
}

func TestTimerAndAWOLRemainingBranches(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	scheduler := &testMockTimeoutScheduler{}
	service := New(store, nil, nil, nil)
	service.Scheduler = scheduler
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)

	// armTurnTimer when Store.Get error
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get err")
	}
	assert.ErrorContains(t, service.armTurnTimer(ctx, "g1"), "get err")
	store.onGet = nil

	// armTurnTimer when already armed and in future (line 68)
	recArmed := GameRecord{
		ID:           "g_already_armed",
		Started:      true,
		Lifecycle:    LifecycleActive,
		MoveTimeout:  30,
		TurnDeadline: now.Add(time.Minute),
		Engine:       game,
		Players: []Player{
			{UserID: "p0", Kind: PlayerHuman},
			{UserID: "p1", Kind: PlayerHuman},
			{UserID: "p2", Kind: PlayerHuman},
		},
	}
	require.NoError(t, store.Create(ctx, recArmed))
	assert.NoError(t, service.armTurnTimer(ctx, "g_already_armed"))

	// RunTurnTimeout when Lifecycle != LifecycleActive (line 134)
	recNotActive := recArmed
	recNotActive.ID = "g_run_not_act"
	recNotActive.Lifecycle = LifecycleCancelled
	require.NoError(t, store.Create(ctx, recNotActive))
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_run_not_act", 0))

	// RunTurnTimeout when seat not human (line 167)
	recBotTurn := recArmed
	recBotTurn.ID = "g_run_bot_turn"
	recBotTurn.TurnDeadline = now.Add(-time.Minute)
	recBotTurn.Players[game.Current].Kind = PlayerRandom
	require.NoError(t, store.Create(ctx, recBotTurn))
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_run_bot_turn", 0))

	// conservativeAWOLAction empty legal actions error
	gameEnded := game
	gameEnded.Phase = preferans.PhaseFinished
	_, err = conservativeAWOLAction(gameEnded, 0)
	require.Error(t, err)
}

func TestRobotsSafetyLimit(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	service.Random = fixedRandom{}
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)

	// All 3 players are random bots, but mock Apply so phase never changes
	// and game runs indefinitely until maxRobotActionsPerAdvance (60)
	recInfinite := GameRecord{
		ID:        "g_infinite_bots",
		Started:   true,
		Lifecycle: LifecycleActive,
		Engine:    game,
		Players: []Player{
			{UserID: "b0", Kind: PlayerRandom},
			{UserID: "b1", Kind: PlayerRandom},
			{UserID: "b2", Kind: PlayerRandom},
		},
	}
	require.NoError(t, store.Create(ctx, recInfinite))
	// advanceRobots will execute actions until either human turn or finished or safety limit
	// Since all are random bots, they will eventually bid/pass and reach a human or finish,
	// or if we intercept update:
	moves := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		moves++
		if moves >= maxRobotActionsPerAdvance {
			return GameRecord{}, nil
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	_ = service.advanceRobots(ctx, "g_infinite_bots")
	store.onUpdate = nil
}

func TestRemainingBranchesService(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	service.Random = fixedRandom{}
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	// 1. CreateGame with pointsPerCoin <= 0
	_, err := service.CreateGame(ctx, Player{UserID: "u1", HandLayout: HandLayoutBySuit}, 0)
	assert.ErrorIs(t, err, ErrInvalidRate)

	// 2. AddRobot with PlayerAI when service.AI == nil
	rec := GameRecord{
		ID: "g_ai_nil", HostUserID: "h", Lifecycle: LifecycleLobby,
		Players: []Player{{UserID: "h", Kind: PlayerHuman}},
	}
	require.NoError(t, store.Create(ctx, rec))
	_, err = service.AddRobot(ctx, "g_ai_nil", "h", PlayerAI, ModelHaiku)
	assert.ErrorIs(t, err, ErrAIUnavailable)

	// 3. AddRobot with invalid AI model
	service.AI = &mockAIClient{}
	_, err = service.AddRobot(ctx, "g_ai_nil", "h", PlayerAI, AIModel("invalid"))
	assert.Error(t, err)

	// 4. SetPointsPerCoin with store get error during expireLobbyIfDue
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get fail")
	}
	_, err = service.SetPointsPerCoin(ctx, "g_ai_nil", "h", 10)
	assert.Error(t, err)

	// 5. SetTimer with store get error during expireLobbyIfDue
	_, err = service.SetTimer(ctx, "g_ai_nil", "h", 30, AWOLRandom)
	assert.Error(t, err)
	store.onGet = nil

	// 6. MintInvite when s.Invites == nil
	_, err = service.MintInvite(ctx, "g_ai_nil", "h")
	assert.Error(t, err)

	// 7. MintInvite when s.Store.Get fails
	service.Invites = &mockInviteService{}
	getCounts := 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCounts++
		if getCounts == 2 {
			return GameRecord{}, errors.New("get fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	_, err = service.MintInvite(ctx, "g_ai_nil", "h")
	assert.Error(t, err)
	store.onGet = nil

	// 8. MintInvite when lobby full (len(game.Players) >= preferans.PlayerCount)
	recFull := GameRecord{
		ID: "g_full", HostUserID: "h", Lifecycle: LifecycleLobby,
		Players: []Player{{UserID: "h"}, {UserID: "p2"}, {UserID: "p3"}},
	}
	require.NoError(t, store.Create(ctx, recFull))
	_, err = service.MintInvite(ctx, "g_full", "h")
	assert.ErrorIs(t, err, ErrLobbyFull)

	// 9. MintInvite concurrent update errors inside Store.Update callback
	// - game.Started
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Started: true}
		return GameRecord{}, apply(&g)
	}
	_, err = service.MintInvite(ctx, "g_ai_nil", "h")
	assert.ErrorIs(t, err, ErrNotInLobby)

	// - effectiveLifecycle != LifecycleLobby
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleCancelled}
		return GameRecord{}, apply(&g)
	}
	_, err = service.MintInvite(ctx, "g_ai_nil", "h")
	assert.ErrorIs(t, err, ErrGameClosed)

	// - effectiveReservationStatus != ReservationOpen
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleLobby, ReservationStatus: ReservationReserved}
		return GameRecord{}, apply(&g)
	}
	_, err = service.MintInvite(ctx, "g_ai_nil", "h")
	assert.ErrorIs(t, err, ErrStakeLocked)

	// - len(game.Players) >= preferans.PlayerCount
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle: LifecycleLobby, ReservationStatus: ReservationOpen,
			Players: []Player{{UserID: "1"}, {UserID: "2"}, {UserID: "3"}},
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.MintInvite(ctx, "g_ai_nil", "h")
	assert.ErrorIs(t, err, ErrLobbyFull)
	store.onUpdate = nil

	// 10. JoinInvite when expireLobbyIfDue fails
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get fail")
	}
	_, err = service.JoinInvite(ctx, "inv1", "tok", Player{UserID: "u2", HandLayout: HandLayoutBySuit})
	assert.Error(t, err)
	store.onGet = nil

	// 11. JoinInvite concurrent update branches:
	// - game.Started
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Started: true}
		return GameRecord{}, apply(&g)
	}
	service.Wallet = &testMockWallet{}
	_, err = service.JoinInvite(ctx, "inv1", "tok", Player{UserID: "u2", HandLayout: HandLayoutBySuit})
	assert.ErrorIs(t, err, ErrNotInLobby)

	// - effectiveLifecycle != LifecycleLobby
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleExpired}
		return GameRecord{}, apply(&g)
	}
	_, err = service.JoinInvite(ctx, "inv1", "tok", Player{UserID: "u2", HandLayout: HandLayoutBySuit})
	assert.ErrorIs(t, err, ErrGameClosed)

	// - len(game.Players) >= preferans.PlayerCount
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle: LifecycleLobby,
			Players:   []Player{{UserID: "1"}, {UserID: "2"}, {UserID: "3"}},
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.JoinInvite(ctx, "inv1", "tok", Player{UserID: "u2", HandLayout: HandLayoutBySuit})
	assert.ErrorIs(t, err, ErrLobbyFull)
	store.onUpdate = nil

	// 12. ResolveInviteShare when Store.Get fails
	getCounts = 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCounts++
		if getCounts == 2 {
			return GameRecord{}, errors.New("get fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	_, _, err = service.ResolveInviteShare(ctx, "inv1", "h")
	assert.Error(t, err)
	store.onGet = nil

	// 13. ResolveInviteShare when requireLobbyHost fails (game started)
	recStarted := GameRecord{ID: "g_started", Started: true, HostUserID: "h"}
	require.NoError(t, store.Create(ctx, recStarted))
	service.Invites = &mockInviteService{
		onResolveForOwner: func(ctx context.Context, inviteID, owner string) (InviteShare, error) {
			return InviteShare{GameID: "g_started"}, nil
		},
	}
	_, _, err = service.ResolveInviteShare(ctx, "inv1", "h")
	assert.ErrorIs(t, err, ErrNotInLobby)

	// 14. RegisterInviteInlineMessage when HostUserID != ownerUserID
	service.Invites = &mockInviteService{
		onResolveForOwner: func(ctx context.Context, inviteID, owner string) (InviteShare, error) {
			return InviteShare{GameID: "g_ai_nil"}, nil
		},
	}
	_, err = service.RegisterInviteInlineMessage(ctx, "inv1", "not_h", "msg1", "en")
	assert.ErrorIs(t, err, ErrInviteNotOwner)

	// 15. RegisterInviteInlineMessage with same ID (replacement) and with > maxInlineInvitesPerGame (rollover)
	_, err = service.RegisterInviteInlineMessage(ctx, "inv1", "h", "dup_msg", "en")
	require.NoError(t, err)
	_, err = service.RegisterInviteInlineMessage(ctx, "inv1", "h", "dup_msg", "en")
	require.NoError(t, err)
	for i := 0; i < 20; i++ {
		_, err = service.RegisterInviteInlineMessage(ctx, "inv1", "h", fmt.Sprintf("inline_%d", i), "en")
		require.NoError(t, err)
	}

	// 16. SetPlayerMessage when expireLobbyIfDue fails
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get fail")
	}
	_, err = service.SetPlayerMessage(ctx, "g_ai_nil", "h", 123, 456, "en")
	assert.Error(t, err)
	store.onGet = nil

	// 17. SetPlayerMessage when LifecycleCancelled
	recCancelled := GameRecord{ID: "g_canc", Lifecycle: LifecycleCancelled, Players: []Player{{UserID: "h"}}}
	require.NoError(t, store.Create(ctx, recCancelled))
	_, err = service.SetPlayerMessage(ctx, "g_canc", "h", 123, 456, "en")
	assert.ErrorIs(t, err, ErrGameClosed)

	// 18. SetPlayerMessage with invalid locale
	recLobby := GameRecord{
		ID: "g_msg_loc", Lifecycle: LifecycleLobby, HostUserID: "h",
		Players: []Player{{UserID: "h", Locale: "invalid_loc"}},
	}
	require.NoError(t, store.Create(ctx, recLobby))
	_, err = service.SetPlayerMessage(ctx, "g_msg_loc", "h", 123, 456, "")
	require.NoError(t, err)

	// 19. StartGame when Store.Get fails
	getCounts = 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCounts++
		if getCounts == 2 {
			return GameRecord{}, errors.New("get fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	_, err = service.StartGame(ctx, "g_ai_nil", "h")
	assert.Error(t, err)
	store.onGet = nil

	// 20. StartGame when game.Started and scheduleActiveGameExpiry fails
	recStartedGame := GameRecord{
		ID: "g_sched_fail", Started: true, HostUserID: "h", Lifecycle: LifecycleActive,
		ActiveExpiresAt: now.Add(time.Hour),
		Players:         []Player{{UserID: "h"}},
	}
	require.NoError(t, store.Create(ctx, recStartedGame))
	service.ActiveScheduler = &mockScheduler{
		onScheduleActiveGameExpiry: func(ctx context.Context, gameID string, nonce int64, due time.Time) error {
			return errors.New("sched fail")
		},
	}
	_, err = service.StartGame(ctx, "g_sched_fail", "h")
	assert.Error(t, err)
	service.ActiveScheduler = nil

	// 21. StartGame when !playersReadyAndReserved
	rec3Players := GameRecord{
		ID: "g_not_ready", HostUserID: "h", Lifecycle: LifecycleLobby,
		Players: []Player{{UserID: "h"}, {UserID: "p2"}, {UserID: "p3"}},
	}
	require.NoError(t, store.Create(ctx, rec3Players))
	_, err = service.StartGame(ctx, "g_not_ready", "h")
	assert.ErrorIs(t, err, ErrPlayerNotReady)

	// 21b. StartGame when startReservedGame succeeds, and when it fails
	recStartOk := GameRecord{
		ID: "g_start_ok", HostUserID: "h", Lifecycle: LifecycleLobby,
		StakeCoins: 10, ReservationStatus: ReservationReserved,
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman, Ready: true, ChatID: 1, MessageID: 1},
			{UserID: "p2", Kind: PlayerHuman, Ready: true, ChatID: 2, MessageID: 2},
			{UserID: "p3", Kind: PlayerHuman, Ready: true, ChatID: 3, MessageID: 3},
		},
		StakeReserved: [3]bool{true, true, true},
	}
	require.NoError(t, store.Create(ctx, recStartOk))
	_, err = service.StartGame(ctx, "g_start_ok", "h")
	require.NoError(t, err)

	recStartFail := recStartOk
	recStartFail.ID = "g_start_fail_rand"
	require.NoError(t, store.Create(ctx, recStartFail))
	service.Random = &mockRandom{err: errors.New("rand fail")}
	_, err = service.StartGame(ctx, "g_start_fail_rand", "h")
	assert.Error(t, err)
	service.Random = fixedRandom{}

	// 22. startReservedGame with != 3 players
	err = service.startReservedGame(ctx, "g_ai_nil")
	assert.ErrorIs(t, err, ErrNeedThreePlayers)

	// 23. startReservedGame with ShuffledDeck error (mock random failing)
	service.Random = &mockRandom{err: errors.New("rand fail")}
	recReadyReserved := GameRecord{
		ID: "g_ready_res", HostUserID: "h", Lifecycle: LifecycleLobby,
		StakeCoins: 10, ReservationStatus: ReservationReserved,
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman, Ready: true, ChatID: 1, MessageID: 1},
			{UserID: "p2", Kind: PlayerHuman, Ready: true, ChatID: 2, MessageID: 2},
			{UserID: "p3", Kind: PlayerHuman, Ready: true, ChatID: 3, MessageID: 3},
		},
		StakeReserved: [3]bool{true, true, true},
	}
	require.NoError(t, store.Create(ctx, recReadyReserved))
	err = service.startReservedGame(ctx, "g_ready_res")
	assert.Error(t, err)

	// 24. startReservedGame with PoolTarget <= 0 and MaxDeals <= 0 (triggers default fallbacks)
	service.Random = fixedRandom{}
	service.PoolTarget = 0
	service.MaxDeals = 0
	err = service.startReservedGame(ctx, "g_ready_res")
	require.NoError(t, err)

	// 25. startReservedGame concurrent update branches inside Store.Update:
	resetReadyRes := func() {
		_ = store.MemoryStore.Create(ctx, recReadyReserved)
		// reset Started
		g, _ := store.MemoryStore.Get(ctx, "g_ready_res")
		g.Started = false
		g.Lifecycle = LifecycleLobby
		_, _ = store.MemoryStore.Update(ctx, "g_ready_res", func(cur *GameRecord) error {
			*cur = recReadyReserved
			return nil
		})
	}

	// - current.Started
	resetReadyRes()
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Started: true}
		return GameRecord{}, apply(&g)
	}
	err = service.startReservedGame(ctx, "g_ready_res")
	assert.NoError(t, err)

	// - effectiveLifecycle != LifecycleLobby
	resetReadyRes()
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleCancelled}
		return GameRecord{}, apply(&g)
	}
	err = service.startReservedGame(ctx, "g_ready_res")
	assert.ErrorIs(t, err, ErrGameClosed)

	// - len(current.Players) != 3
	resetReadyRes()
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleLobby}
		return GameRecord{}, apply(&g)
	}
	err = service.startReservedGame(ctx, "g_ready_res")
	assert.ErrorIs(t, err, ErrNeedThreePlayers)

	// - !playersReadyAndReserved(*current)
	resetReadyRes()
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle: LifecycleLobby,
			Players:   []Player{{UserID: "1"}, {UserID: "2"}, {UserID: "3"}},
		}
		return GameRecord{}, apply(&g)
	}
	err = service.startReservedGame(ctx, "g_ready_res")
	assert.ErrorIs(t, err, ErrPlayerNotReady)
	store.onUpdate = nil

	// 26. PerformAction when loadView fails on second Get
	deck, err := preferans.ShuffledDeck(fixedRandom{})
	require.NoError(t, err)
	gEng, err := preferans.NewGame(deck, 10, 1)
	require.NoError(t, err)
	recActiveAction := GameRecord{
		ID: "g_act_view_fail", HostUserID: "h", Lifecycle: LifecycleActive, Started: true,
		Engine:  gEng,
		Players: []Player{{UserID: "p0", Kind: PlayerRandom}, {UserID: "p1", Kind: PlayerRandom}, {UserID: "p2", Kind: PlayerRandom}},
	}
	recActiveAction.Players[gEng.Current] = Player{UserID: "h", Kind: PlayerHuman}
	require.NoError(t, store.Create(ctx, recActiveAction))
	act := gEng.LegalActions(gEng.Current)[0]
	loadFail := false
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		if loadFail {
			return GameRecord{}, errors.New("loadView fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		rec, err := store.MemoryStore.Update(ctx, id, apply)
		loadFail = true
		return rec, err
	}
	_, err = service.Act(ctx, "g_act_view_fail", "h", act.ID(), recActiveAction.TurnNonce)
	assert.Error(t, err)
	store.onGet = nil
	store.onUpdate = nil

	// 27. HumanViews with non-human player and player with MessageID == 0
	recMixed := GameRecord{
		ID: "g_mixed", HostUserID: "h", Lifecycle: LifecycleLobby,
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman, MessageID: 10},
			{UserID: "bot", Kind: PlayerRandom, MessageID: 20},
			{UserID: "h2", Kind: PlayerHuman, MessageID: 0},
		},
	}
	require.NoError(t, store.Create(ctx, recMixed))
	views, err := service.HumanViews(ctx, "g_mixed")
	require.NoError(t, err)
	assert.Len(t, views, 1)

	// 28. requireLobbyHost when game.Started
	err = requireLobbyHost(&GameRecord{Started: true}, "h")
	assert.ErrorIs(t, err, ErrNotInLobby)

	// 29. requireMutableLobbyHost when game.StakeCoins > 0 or anyStakeReserved
	err = requireMutableLobbyHost(&GameRecord{HostUserID: "h", StakeCoins: 10}, "h")
	assert.ErrorIs(t, err, ErrStakeLocked)
	err = requireMutableLobbyHost(&GameRecord{HostUserID: "h", StakeReserved: [3]bool{true, false, false}}, "h")
	assert.ErrorIs(t, err, ErrStakeLocked)

	// 30. requireMutableLobbyHost when player.IsHuman() && player.Ready
	err = requireMutableLobbyHost(&GameRecord{
		HostUserID: "h",
		Players:    []Player{{UserID: "h", Kind: PlayerHuman, Ready: true}},
	}, "h")
	assert.ErrorIs(t, err, ErrStakeLocked)

	// 31. normalizeRobotNames with 3 random robots (reaches default: player.Name = Random 3)
	threeRobots := []Player{
		{Kind: PlayerRandom},
		{Kind: PlayerRandom},
		{Kind: PlayerRandom},
	}
	normalizeRobotNames(threeRobots)
	assert.Equal(t, "Random 3", threeRobots[2].Name)
}

func TestRemainingBranchesStakes(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	// 1. SetPlayerStake when s.Wallet == nil
	rec := GameRecord{
		ID: "g_stake", HostUserID: "h", Lifecycle: LifecycleLobby,
		Players: []Player{{UserID: "h", Kind: PlayerHuman}},
	}
	require.NoError(t, store.Create(ctx, rec))
	_, err := service.SetPlayerStake(ctx, "g_stake", "h", 10)
	assert.Error(t, err)

	// 2. SetPlayerStake when balance < maxStakeCoins
	service.Wallet = &testMockWallet{
		onBalance: func(ctx context.Context, userID string) (int, error) {
			return 5, nil
		},
	}
	_, err = service.SetPlayerStake(ctx, "g_stake", "h", 10)
	assert.ErrorIs(t, err, ErrInvalidStake)

	// 3. SetPlayerStake inside update callback:
	service.Wallet = &testMockWallet{
		onBalance: func(ctx context.Context, userID string) (int, error) {
			return 100, nil
		},
	}
	// - game.Started
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleLobby, Started: true}
		return GameRecord{}, apply(&g)
	}
	_, err = service.SetPlayerStake(ctx, "g_stake", "h", 10)
	assert.ErrorIs(t, err, ErrNotInLobby)

	// - effectiveReservationStatus != ReservationOpen
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleLobby, ReservationStatus: ReservationReserved}
		return GameRecord{}, apply(&g)
	}
	_, err = service.SetPlayerStake(ctx, "g_stake", "h", 10)
	assert.ErrorIs(t, err, ErrStakeLocked)

	// - game.Players[seat].Ready
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle:         LifecycleLobby,
			ReservationStatus: ReservationOpen,
			Players:           []Player{{UserID: "h", Kind: PlayerHuman, Ready: true}},
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.SetPlayerStake(ctx, "g_stake", "h", 10)
	assert.ErrorIs(t, err, ErrStakeLocked)
	store.onUpdate = nil

	// 4. SetReady when expireLobbyIfDue fails
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get fail")
	}
	_, err = service.SetReady(ctx, "g_stake", "h", true)
	assert.Error(t, err)
	store.onGet = nil

	// 5. SetReady inside update callback:
	// - game.Started && ready
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Started: true,
			Players: []Player{{UserID: "h", Kind: PlayerHuman, Ready: true}},
		}
		return g, apply(&g)
	}
	_, err = service.SetReady(ctx, "g_stake", "h", true)
	assert.NoError(t, err)

	// - effectiveLifecycle != LifecycleLobby
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Lifecycle: LifecycleCancelled}
		return GameRecord{}, apply(&g)
	}
	_, err = service.SetReady(ctx, "g_stake", "h", true)
	assert.ErrorIs(t, err, ErrGameClosed)

	// - reservationStatus != ReservationOpen:
	//   ready && game.Players[seat].Ready && ReservationReserved -> returns nil
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle:         LifecycleLobby,
			ReservationStatus: ReservationReserved,
			Players: []Player{
				{UserID: "h", Kind: PlayerHuman, Ready: true},
				{UserID: "p2", Kind: PlayerRandom},
				{UserID: "p3", Kind: PlayerRandom},
			},
		}
		return g, apply(&g)
	}
	_, err = service.SetReady(ctx, "g_stake", "h", true)
	assert.NoError(t, err)

	//   otherwise -> ErrStakeLocked
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle:         LifecycleLobby,
			ReservationStatus: ReservationRefunding,
			Players: []Player{
				{UserID: "h", Kind: PlayerHuman, Ready: false},
				{UserID: "p2", Kind: PlayerRandom},
				{UserID: "p3", Kind: PlayerRandom},
			},
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.SetReady(ctx, "g_stake", "h", true)
	assert.ErrorIs(t, err, ErrStakeLocked)

	// - ready && (ChatID == 0 || MessageID == 0) -> ErrPlayerNotReady
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle:         LifecycleLobby,
			ReservationStatus: ReservationOpen,
			Players: []Player{
				{UserID: "h", Kind: PlayerHuman, Ready: false, ChatID: 0},
				{UserID: "p2", Kind: PlayerRandom},
				{UserID: "p3", Kind: PlayerRandom},
			},
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.SetReady(ctx, "g_stake", "h", true)
	assert.ErrorIs(t, err, ErrPlayerNotReady)
	store.onUpdate = nil

	// 6. SetReady when RetryReservation fails
	recAllReady := GameRecord{
		ID: "g_ready_fail", HostUserID: "h", Lifecycle: LifecycleLobby,
		ReservationStatus: ReservationOpen,
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman, Ready: true, ChatID: 1, MessageID: 1, MaxStakeCoins: 10},
			{UserID: "p2", Kind: PlayerRandom, Ready: true, MaxStakeCoins: 10},
			{UserID: "p3", Kind: PlayerRandom, Ready: true, MaxStakeCoins: 10},
		},
	}
	require.NoError(t, store.Create(ctx, recAllReady))
	service.Wallet = &testMockWallet{
		onBalance: func(ctx context.Context, userID string) (int, error) {
			return 0, nil // balance < stake
		},
	}
	_, err = service.SetReady(ctx, "g_ready_fail", "h", true)
	assert.Error(t, err)

	// 7. RetryReservation when Store.Get fails
	getCounts := 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCounts++
		if getCounts == 2 {
			return GameRecord{}, errors.New("get fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	err = service.RetryReservation(ctx, "g_ready_fail")
	assert.Error(t, err)
	store.onGet = nil

	// 8. reserveAgreedStake inside first update callback: ErrConcurrentUpdate
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Started: true}
		return GameRecord{}, apply(&g)
	}
	_, err = service.reserveAgreedStake(ctx, recAllReady)
	assert.ErrorIs(t, err, ErrConcurrentUpdate)
	store.onUpdate = nil

	// 9. reserveAgreedStake when IntendedStakeCoins <= 0 and minimumStake <= 0
	recZeroStake := recAllReady
	recZeroStake.ReservationStatus = ReservationReserving
	recZeroStake.IntendedStakeCoins = 0
	recZeroStake.Players = append([]Player(nil), recAllReady.Players...)
	recZeroStake.Players[0].MaxStakeCoins = 0
	_, err = service.reserveAgreedStake(ctx, recZeroStake)
	assert.ErrorIs(t, err, ErrInvalidStake)

	// 10. reserveAgreedStake inside StakeAttempted update: ErrConcurrentUpdate
	service.Wallet = &testMockWallet{
		onBalance: func(ctx context.Context, userID string) (int, error) {
			return 100, nil
		},
	}
	recReserving := recAllReady
	recReserving.ID = "g_res_attempt_err"
	recReserving.ReservationStatus = ReservationReserving
	recReserving.IntendedStakeCoins = 10
	recReserving.Players = append([]Player(nil), recAllReady.Players...)
	require.NoError(t, store.Create(ctx, recReserving))
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Started: true}
		return GameRecord{}, apply(&g)
	}
	_, err = service.reserveAgreedStake(ctx, recReserving)
	assert.ErrorIs(t, err, ErrConcurrentUpdate)
	store.onUpdate = nil

	// 11. reserveAgreedStake inside final update: ErrConcurrentUpdate
	recReservedWait := recReserving
	recReservedWait.ID = "g_res_final_err"
	recReservedWait.StakeAttempted = [3]bool{true, false, false}
	recReservedWait.StakeReserved = [3]bool{true, false, false}
	recReservedWait.Players = append([]Player(nil), recReserving.Players...)
	require.NoError(t, store.Create(ctx, recReservedWait))

	// - IntendedStakeCoins mismatch (line 274)
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle:          LifecycleLobby,
			ReservationStatus:  ReservationReserving,
			IntendedStakeCoins: 999,
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.reserveAgreedStake(ctx, recReservedWait)
	assert.ErrorIs(t, err, ErrConcurrentUpdate)

	// - human player not reserved (line 278)
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Lifecycle:          LifecycleLobby,
			ReservationStatus:  ReservationReserving,
			IntendedStakeCoins: 10,
			Players:            recReservedWait.Players,
			StakeReserved:      [3]bool{false, false, false},
		}
		return GameRecord{}, apply(&g)
	}
	_, err = service.reserveAgreedStake(ctx, recReservedWait)
	assert.ErrorIs(t, err, ErrConcurrentUpdate)
	store.onUpdate = nil

	// 12. allPlayersReady when player.IsHuman() && (player.ChatID == 0 || player.MessageID == 0)
	gHumanNoChat := recAllReady
	gHumanNoChat.Players = append([]Player(nil), recAllReady.Players...)
	gHumanNoChat.Players[0].ChatID = 0
	assert.False(t, allPlayersReady(gHumanNoChat))

	// 13. playersReadyAndReserved when player.IsHuman() && !game.StakeReserved[seat]
	gHumanNotReserved := recAllReady
	gHumanNotReserved.Players = append([]Player(nil), recAllReady.Players...)
	gHumanNotReserved.StakeCoins = 10
	gHumanNotReserved.ReservationStatus = ReservationReserved
	gHumanNotReserved.StakeReserved = [3]bool{false, false, false}
	assert.False(t, playersReadyAndReserved(gHumanNotReserved))
}

func TestRemainingBranchesLifecycle(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }

	// 1. RunLobbyExpiry when effectiveLifecycle == LifecycleActive
	service.Scheduler = &mockScheduler{}
	recActive := GameRecord{
		ID: "g_run_lobby_act", Lifecycle: LifecycleActive, Started: true,
	}
	require.NoError(t, store.Create(ctx, recActive))
	assert.NoError(t, service.RunLobbyExpiry(ctx, "g_run_lobby_act", now))

	// 2. RunLobbyExpiry when game.Started or Lifecycle != LifecycleLobby or LobbyExpiresAt.IsZero()
	recCancelled := GameRecord{
		ID: "g_run_lobby_canc", Lifecycle: LifecycleCancelled,
	}
	require.NoError(t, store.Create(ctx, recCancelled))
	assert.NoError(t, service.RunLobbyExpiry(ctx, "g_run_lobby_canc", now))

	// 3. RunActiveGameExpiry when effectiveLifecycle != LifecycleActive or game.Engine.IsFinished()
	assert.NoError(t, service.RunActiveGameExpiry(ctx, "g_run_lobby_canc", 0, now))

	// 4. expireActiveGame when stale active expiry and Store.Get fails
	recStaleExpiry := GameRecord{
		ID: "g_stale_exp", Lifecycle: LifecycleActive, Started: true,
		ActiveExpiryNonce: 1, ActiveExpiresAt: now.Add(time.Hour),
	}
	require.NoError(t, store.Create(ctx, recStaleExpiry))
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errStaleActiveGameExpiry
	}
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		return GameRecord{}, errors.New("get fail after stale")
	}
	err := service.expireActiveGame(ctx, recStaleExpiry)
	assert.Error(t, err)
	store.onUpdate = nil
	store.onGet = nil

	// 5. CancelGame when viewFor(latest, hostUserID) returns error
	recCancelBadHost := GameRecord{
		ID: "g_cancel_bad_host", Lifecycle: LifecycleLobby, HostUserID: "h",
		Players: []Player{{UserID: "other"}},
	}
	require.NoError(t, store.Create(ctx, recCancelBadHost))
	_, err = service.CancelGame(ctx, "g_cancel_bad_host", "h")
	assert.ErrorIs(t, err, ErrPlayerNotFound)

	// 6. RetryRefund when lifecycle != LifecycleCancelled && lifecycle != LifecycleExpired
	recLobbyNoRefund := GameRecord{
		ID: "g_no_refund", Lifecycle: LifecycleLobby,
	}
	require.NoError(t, store.Create(ctx, recLobbyNoRefund))
	err = service.RetryRefund(ctx, "g_no_refund")
	assert.ErrorIs(t, err, ErrGameClosed)

	// 7. RetryRefund inside StakeReserved update: ErrConcurrentUpdate and other error
	service.Wallet = &testMockWallet{}
	recRefundAttempt := GameRecord{
		ID: "g_refund_attempt", Lifecycle: LifecycleCancelled,
		IntendedStakeCoins: 10,
		Players:            []Player{{UserID: "h", Kind: PlayerHuman}},
		StakeAttempted:     [3]bool{true, false, false},
		StakeReserved:      [3]bool{false, false, false},
	}
	require.NoError(t, store.Create(ctx, recRefundAttempt))
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Players: nil}
		return GameRecord{}, apply(&g)
	}
	err = service.RetryRefund(ctx, "g_refund_attempt")
	assert.ErrorIs(t, err, ErrConcurrentUpdate)

	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update fail")
	}
	err = service.RetryRefund(ctx, "g_refund_attempt")
	assert.Error(t, err)
	store.onUpdate = nil

	// 8. RetryRefund inside StakeRefunded update: ErrConcurrentUpdate
	recRefundReserved := recRefundAttempt
	recRefundReserved.ID = "g_refund_res"
	recRefundReserved.StakeReserved = [3]bool{true, false, false}
	require.NoError(t, store.Create(ctx, recRefundReserved))
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Players: nil}
		return GameRecord{}, apply(&g)
	}
	err = service.RetryRefund(ctx, "g_refund_res")
	assert.ErrorIs(t, err, ErrConcurrentUpdate)
	store.onUpdate = nil

	// 9. RetryRefund inside final update: ErrConcurrentUpdate
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{
			Players:        recRefundReserved.Players,
			StakeAttempted: [3]bool{true, false, false},
			StakeRefunded:  [3]bool{false, false, false},
		}
		return GameRecord{}, apply(&g)
	}
	err = service.RetryRefund(ctx, "g_refund_res")
	assert.ErrorIs(t, err, ErrConcurrentUpdate)
	store.onUpdate = nil

	// 10. setReservationError when lifecycle is cancelled/expired and status is ReservationRefunded
	recRefunded := GameRecord{
		ID: "g_refunded", Lifecycle: LifecycleCancelled, ReservationStatus: ReservationRefunded,
	}
	require.NoError(t, store.Create(ctx, recRefunded))
	service.setReservationError(ctx, "g_refunded", "msg")
}

func TestRemainingBranchesRobots(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }
	service.Random = fixedRandom{}

	// 1. advanceRobots when record.Engine.Phase == preferans.PhaseFinished -> settleFinishedGame
	deck, err := preferans.ShuffledDeck(fixedRandom{})
	require.NoError(t, err)
	gFin, err := preferans.NewGame(deck, 10, 1)
	require.NoError(t, err)
	gFin.Phase = preferans.PhaseFinished
	recFin := GameRecord{
		ID: "g_adv_fin", Lifecycle: LifecycleActive, Started: true,
		Engine:     gFin,
		Settled:    true,
		StakeCoins: 10,
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman},
			{UserID: "b1", Kind: PlayerRandom},
			{UserID: "b2", Kind: PlayerRandom},
		},
	}
	require.NoError(t, store.Create(ctx, recFin))
	err = service.advanceRobots(ctx, "g_adv_fin")
	assert.NoError(t, err)

	// 2. advanceRobots in PhaseBetweenDeals:
	gBet, err := preferans.NewGame(deck, 10, 1)
	require.NoError(t, err)
	gBet.Phase = preferans.PhaseBetweenDeals
	recBetween := GameRecord{
		ID: "g_adv_between", Lifecycle: LifecycleActive, Started: true,
		Engine: gBet, Revision: 5,
		Players: []Player{{UserID: "b1", Kind: PlayerRandom}},
	}
	require.NoError(t, store.Create(ctx, recBetween))

	// - current.Revision != expectedRevision -> ErrConcurrentUpdate, continue
	iter := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		iter++
		if iter == 1 {
			g := GameRecord{Revision: 999}
			return GameRecord{}, apply(&g)
		}
		// then cause StartNextDeal error
		g := GameRecord{Revision: 5, Engine: preferans.Game{Phase: preferans.PhasePlaying}}
		return GameRecord{}, apply(&g)
	}
	err = service.advanceRobots(ctx, "g_adv_between")
	assert.Error(t, err)
	store.onUpdate = nil

	// 3. advanceRobots in robot turn:
	// - current.Revision != expectedRevision -> ErrConcurrentUpdate
	// - current.Engine.Apply error
	gTurn, err := preferans.NewGame(deck, 10, 1)
	require.NoError(t, err)
	recTurn := GameRecord{
		ID: "g_adv_turn", Lifecycle: LifecycleActive, Started: true,
		Engine: gTurn, Revision: 10,
		Players: []Player{
			{UserID: "b0", Kind: PlayerRandom},
			{UserID: "b1", Kind: PlayerRandom},
			{UserID: "b2", Kind: PlayerRandom},
		},
	}
	require.NoError(t, store.Create(ctx, recTurn))
	turnIter := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		turnIter++
		if turnIter == 1 {
			g := GameRecord{Revision: 999}
			return GameRecord{}, apply(&g)
		}
		g := GameRecord{Revision: 10, Engine: preferans.Game{Phase: preferans.PhaseFinished}}
		return GameRecord{}, apply(&g)
	}
	err = service.advanceRobots(ctx, "g_adv_turn")
	assert.Error(t, err)
	store.onUpdate = nil

	// 4. chooseAIAction when attemptTimeout <= 0
	service.AI = &mockAIClient{
		response: `{"action": "pass"}`,
	}
	service.AIAttemptTimeout = 0
	recAI := recTurn
	curr := recTurn.Engine.Current
	recAI.Players[curr] = Player{UserID: "b_curr", Kind: PlayerAI, AIModel: ModelHaiku}
	_, _, err = service.chooseRobotAction(ctx, recAI, curr)
	assert.NoError(t, err)

	// 5. chooseAIAction fallback error when randomLegalAction returns error
	service.AI = &mockAIClient{
		response: `{"action": "illegal"}`,
	}
	recAIBad := recAI
	recAIBad.Engine.Phase = preferans.PhaseFinished
	currSeatAI := recTurn.Engine.Current
	recAIBad.Players[currSeatAI] = Player{UserID: "b_ai", Kind: PlayerAI, AIModel: ModelHaiku}
	_, _, err = service.chooseRobotAction(ctx, recAIBad, currSeatAI)
	assert.Error(t, err)

	// 6. parseAIAction when action is empty string
	_, err = parseAIAction(`{"action": "   "}`)
	assert.Error(t, err)

	// 7. RetrySettlement:
	// - record.Settled -> return nil
	recSettled := recFin
	recSettled.ID = "g_settled_already"
	recSettled.Settled = true
	require.NoError(t, store.Create(ctx, recSettled))
	assert.NoError(t, service.RetrySettlement(ctx, recSettled.ID))

	// - inside first update: current.Settled -> return nil; !Engine.IsFinished -> ErrConcurrentUpdate
	recUnsettledFin := recFin
	recUnsettledFin.ID = "g_settle_concurrent"
	recUnsettledFin.Settled = false
	recUnsettledFin.StakeCoins = 10
	service.Wallet = &testMockWallet{}
	require.NoError(t, store.Create(ctx, recUnsettledFin))

	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Settled: true}
		return GameRecord{}, apply(&g)
	}
	assert.NoError(t, service.RetrySettlement(ctx, "g_settle_concurrent"))

	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{Settled: false, Engine: preferans.Game{Phase: preferans.PhasePlaying}}
		return GameRecord{}, apply(&g)
	}
	assert.ErrorIs(t, service.RetrySettlement(ctx, "g_settle_concurrent"), ErrConcurrentUpdate)
	store.onUpdate = nil

	// payout awarded update branches:
	// - current.Settled -> return nil (line 294)
	recPayout1 := recUnsettledFin
	recPayout1.ID = "g_settle_payout_1"
	recPayout1.SettlementStatus = SettlementPending
	recPayout1.StakeReserved = [3]bool{true, false, false}
	require.NoError(t, store.Create(ctx, recPayout1))

	upCount := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		upCount++
		if upCount >= 2 {
			g := recPayout1
			g.Settled = true
			return g, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	assert.NoError(t, service.RetrySettlement(ctx, "g_settle_payout_1"))
	store.onUpdate = nil

	// - effectiveSettlementStatus != Pending -> ErrConcurrentUpdate (line 299)
	recPayout2 := recUnsettledFin
	recPayout2.ID = "g_settle_payout_2"
	recPayout2.SettlementStatus = SettlementPending
	recPayout2.StakeReserved = [3]bool{true, false, false}
	require.NoError(t, store.Create(ctx, recPayout2))

	upCount = 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		upCount++
		if upCount == 2 {
			g := recPayout2
			g.SettlementStatus = SettlementSettled
			return GameRecord{}, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	assert.ErrorIs(t, service.RetrySettlement(ctx, "g_settle_payout_2"), ErrConcurrentUpdate)
	store.onUpdate = nil

	// - inside final update: current.Settled -> return nil (line 312)
	recPayout3 := recUnsettledFin
	recPayout3.ID = "g_settle_payout_3"
	recPayout3.SettlementStatus = SettlementPending
	recPayout3.StakeReserved = [3]bool{true, false, false}
	require.NoError(t, store.Create(ctx, recPayout3))

	upCount = 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		upCount++
		if upCount == 3 {
			g := recPayout3
			g.Settled = true
			return g, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	assert.NoError(t, service.RetrySettlement(ctx, "g_settle_payout_3"))
	store.onUpdate = nil

	// - inside final update: !PayoutAwarded -> ErrConcurrentUpdate (line 316)
	recPayout4 := recUnsettledFin
	recPayout4.ID = "g_settle_payout_4"
	recPayout4.SettlementStatus = SettlementPending
	recPayout4.StakeReserved = [3]bool{true, false, false}
	require.NoError(t, store.Create(ctx, recPayout4))

	upCount = 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		upCount++
		if upCount == 3 {
			g := recPayout4
			g.SettlementStatus = SettlementPending
			g.PayoutAwarded = [3]bool{false, false, false}
			return GameRecord{}, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	assert.ErrorIs(t, service.RetrySettlement(ctx, "g_settle_payout_4"), ErrConcurrentUpdate)
	store.onUpdate = nil
}

func TestRemainingBranchesTimer(t *testing.T) {
	ctx := context.Background()
	store := &testMockStore{MemoryStore: NewMemoryStore()}
	service := New(store, nil, nil, nil)
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }
	service.Scheduler = &mockScheduler{}

	deck, err := preferans.ShuffledDeck(fixedRandom{})
	require.NoError(t, err)
	gEng, err := preferans.NewGame(deck, 10, 1)
	require.NoError(t, err)

	recArmed := GameRecord{
		ID: "g_arm_test", Lifecycle: LifecycleActive, Started: true,
		Engine: gEng, MoveTimeout: 30, Revision: 1, TurnNonce: 1, TurnDeadline: now.Add(30 * time.Second),
		Players: []Player{
			{UserID: "h", Kind: PlayerHuman},
			{UserID: "b1", Kind: PlayerRandom},
			{UserID: "b2", Kind: PlayerRandom},
		},
	}
	recArmed.Players[gEng.Current] = Player{UserID: "h", Kind: PlayerHuman}
	require.NoError(t, store.Create(ctx, recArmed))

	// 1. armTurnTimer disarm loop branches (MoveTimeout == 0):
	recArmedNoTimeout := recArmed
	recArmedNoTimeout.ID = "g_arm_disarm"
	recArmedNoTimeout.MoveTimeout = 0
	require.NoError(t, store.Create(ctx, recArmedNoTimeout))

	// - !turn.matches(*current) -> errStaleTurnTimeout
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := GameRecord{TurnNonce: 999}
		return GameRecord{}, apply(&g)
	}
	assert.NoError(t, service.armTurnTimer(ctx, recArmedNoTimeout.ID))

	// - current.Revision != expectedRevision -> ErrConcurrentUpdate; reloadSameTimerTurn returns errStaleTurnTimeout
	reloadCount := 0
	disarmGetCount := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		reloadCount++
		if reloadCount == 1 {
			g := recArmedNoTimeout
			g.Revision = 999
			return GameRecord{}, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		disarmGetCount++
		if disarmGetCount > 1 {
			return GameRecord{TurnNonce: 999}, nil
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.NoError(t, service.armTurnTimer(ctx, recArmedNoTimeout.ID))
	store.onGet = nil
	store.onUpdate = nil

	// - other error from reloadSameTimerTurn
	disarmGetCount = 0
	reloadCount = 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		reloadCount++
		if reloadCount == 1 {
			g := recArmedNoTimeout
			g.Revision = 999
			return GameRecord{}, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		disarmGetCount++
		if disarmGetCount > 1 {
			return GameRecord{}, errors.New("reload fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.Error(t, service.armTurnTimer(ctx, recArmedNoTimeout.ID))
	store.onGet = nil
	store.onUpdate = nil

	// - other error from update in disarm loop
	store.onGet = nil
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update fail")
	}
	assert.Error(t, service.armTurnTimer(ctx, recArmedNoTimeout.ID))
	store.onUpdate = nil

	// 2. armTurnTimer arm loop branches:
	recUnarmed := recArmed
	recUnarmed.ID = "g_arm_loop"
	recUnarmed.TurnDeadline = time.Time{}
	require.NoError(t, store.Create(ctx, recUnarmed))

	resetUnarmed := func() {
		_, _ = store.MemoryStore.Update(ctx, recUnarmed.ID, func(g *GameRecord) error {
			g.TurnDeadline = time.Time{}
			return nil
		})
	}

	// - reloadSameTimerTurn returns errStaleTurnTimeout
	resetUnarmed()
	armIter := 0
	armGetCount := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		armIter++
		if armIter == 1 {
			g := recUnarmed
			g.Revision = 999
			return GameRecord{}, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		armGetCount++
		if armGetCount > 1 {
			return GameRecord{TurnNonce: 999}, nil
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.NoError(t, service.armTurnTimer(ctx, recUnarmed.ID))
	store.onGet = nil
	store.onUpdate = nil

	// - reloadSameTimerTurn returns other error
	resetUnarmed()
	armIter = 0
	armGetCount = 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		armIter++
		if armIter == 1 {
			g := recUnarmed
			g.Revision = 999
			return GameRecord{}, apply(&g)
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		armGetCount++
		if armGetCount > 1 {
			return GameRecord{}, errors.New("reload fail arm")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.Error(t, service.armTurnTimer(ctx, recUnarmed.ID))
	store.onGet = nil
	store.onUpdate = nil

	// - other error from update in arm loop
	resetUnarmed()
	store.onGet = nil
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("update fail arm")
	}
	assert.Error(t, service.armTurnTimer(ctx, recUnarmed.ID))
	store.onUpdate = nil

	// 3. RunTurnTimeout branches:
	// - Store.Get returns error on 2nd Get
	getCounts := 0
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		getCounts++
		if getCounts == 2 {
			return GameRecord{}, errors.New("get timeout fail")
		}
		return store.MemoryStore.Get(ctx, id)
	}
	assert.Error(t, service.RunTurnTimeout(ctx, "g_arm_test", 1))
	store.onGet = nil

	// - deliveredTurn.matches false on second iteration
	recTimeoutTurn := recArmed
	recTimeoutTurn.ID = "g_to_stale_turn"
	recTimeoutTurn.TurnDeadline = now.Add(-time.Second)
	currSeat := recTimeoutTurn.Engine.Current
	recTimeoutTurn.Players[currSeat] = Player{UserID: "h", Kind: PlayerHuman}
	require.NoError(t, store.Create(ctx, recTimeoutTurn))
	toIter := 0
	toGetCount := 0
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		if id == "g_to_stale_turn" {
			toIter++
			if toIter == 1 {
				return store.MemoryStore.Update(ctx, id, func(current *GameRecord) error {
					current.Revision = 999
					return apply(current)
				})
			}
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	store.onGet = func(ctx context.Context, id string) (GameRecord, error) {
		g, err := store.MemoryStore.Get(ctx, id)
		if err != nil {
			return g, err
		}
		if id == "g_to_stale_turn" {
			toGetCount++
			if toGetCount >= 3 {
				g.Engine.Phase = preferans.PhasePlaying
			}
		}
		return g, nil
	}
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_to_stale_turn", recTimeoutTurn.TurnNonce))
	store.onGet = nil
	store.onUpdate = nil

	// - awolAction returns error
	recTimeoutBadAWOL := recTimeoutTurn
	recTimeoutBadAWOL.ID = "g_to_bad_awol"
	recTimeoutBadAWOL.AWOLStrategy = "unknown"
	require.NoError(t, store.Create(ctx, recTimeoutBadAWOL))
	assert.Error(t, service.RunTurnTimeout(ctx, "g_to_bad_awol", recTimeoutBadAWOL.TurnNonce))

	// - inside update callback: s.Now().UTC().Before(current.TurnDeadline) -> errStaleTurnTimeout (line 193)
	recTimeoutArm := recTimeoutTurn
	recTimeoutArm.ID = "g_to_zero_dl"
	require.NoError(t, store.Create(ctx, recTimeoutArm))
	originalNow := service.Now
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		if id == "g_to_zero_dl" {
			service.Now = func() time.Time { return recTimeoutArm.TurnDeadline.Add(-time.Hour) }
		}
		return store.MemoryStore.Update(ctx, id, apply)
	}
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_to_zero_dl", recTimeoutArm.TurnNonce))
	service.Now = originalNow
	store.onUpdate = nil

	// - inside update callback: Engine.Apply error
	recTimeoutApplyErr := recTimeoutArm
	recTimeoutApplyErr.ID = "g_to_apply_err"
	recTimeoutApplyErr.Engine.Phase = preferans.PhasePlaying
	recTimeoutApplyErr.Engine.CurrentHand = recTimeoutApplyErr.Engine.Current
	recTimeoutApplyErr.Engine.Hands[recTimeoutApplyErr.Engine.Current] = []preferans.Card{{Suit: preferans.Spades, Rank: 7}}
	require.NoError(t, store.Create(ctx, recTimeoutApplyErr))
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		g := recTimeoutApplyErr
		g.Engine.Hands[g.Engine.CurrentHand] = nil
		return GameRecord{}, apply(&g)
	}
	assert.Error(t, service.RunTurnTimeout(ctx, "g_to_apply_err", recTimeoutApplyErr.TurnNonce))

	// - ErrConcurrentUpdate and ctx.Err() != nil
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, ErrConcurrentUpdate
	}
	assert.Error(t, service.RunTurnTimeout(canceledCtx, "g_to_zero_dl", recTimeoutArm.TurnNonce))

	// - update returns other error
	store.onUpdate = func(ctx context.Context, id string, apply func(*GameRecord) error) (GameRecord, error) {
		return GameRecord{}, errors.New("timeout update fail")
	}
	assert.Error(t, service.RunTurnTimeout(ctx, "g_to_zero_dl", recTimeoutArm.TurnNonce))
	store.onUpdate = nil
}
