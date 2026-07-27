// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type fixedRandom struct{ value int }

func (r fixedRandom) Intn(n int) (int, error) {
	if n <= 0 {
		return 0, fmt.Errorf("bad bound")
	}
	return r.value % n, nil
}

type fakeWallet struct {
	balances map[string]int
	stakes   []walletCall
	awards   []walletCall
}

type walletCall struct {
	userID string
	amount int
	key    string
}

func (w *fakeWallet) EnsureDailyAllowance(_ context.Context, userID string) error {
	if _, ok := w.balances[userID]; !ok {
		w.balances[userID] = 500
	}
	return nil
}

func (w *fakeWallet) Balance(_ context.Context, userID string) (int, error) {
	return w.balances[userID], nil
}

func (w *fakeWallet) Stake(_ context.Context, userID string, amount int, key string) error {
	w.stakes = append(w.stakes, walletCall{userID, amount, key})
	w.balances[userID] -= amount
	return nil
}

func (w *fakeWallet) Award(_ context.Context, userID string, amount int, key string) error {
	w.awards = append(w.awards, walletCall{userID, amount, key})
	w.balances[userID] += amount
	return nil
}

type fakeInvites struct {
	gameID   string
	accepted []string
	shareErr error
}

func (f *fakeInvites) Mint(_ context.Context, gameID, _ string) (Invite, error) {
	f.gameID = gameID
	return Invite{ID: "invite1", Token: "1234"}, nil
}

func (f *fakeInvites) Resolve(_ context.Context, inviteID, token string) (string, error) {
	if inviteID != "invite1" || token != "1234" {
		return "", fmt.Errorf("bad invite")
	}
	return f.gameID, nil
}

func (f *fakeInvites) ResolveForOwner(_ context.Context, inviteID, ownerUserID string) (InviteShare, error) {
	if f.shareErr != nil {
		return InviteShare{}, f.shareErr
	}
	if inviteID != "invite1" || ownerUserID != "host" {
		return InviteShare{}, fmt.Errorf("bad owned invite")
	}
	return InviteShare{Invite: Invite{ID: inviteID, Token: "1234"}, GameID: f.gameID}, nil
}

func (f *fakeInvites) Accept(_ context.Context, _, _ string, userID string) error {
	f.accepted = append(f.accepted, userID)
	return nil
}

type scriptedAI struct {
	responses []string
	requests  []AIRequest
}

type scheduledTimeout struct {
	gameID string
	nonce  int64
	dueAt  time.Time
}

type fakeTimeoutScheduler struct {
	jobs []scheduledTimeout
}

func (s *fakeTimeoutScheduler) ScheduleTurnTimeout(
	_ context.Context,
	gameID string,
	nonce int64,
	dueAt time.Time,
) error {
	s.jobs = append(s.jobs, scheduledTimeout{gameID: gameID, nonce: nonce, dueAt: dueAt})
	return nil
}

func (a *scriptedAI) Complete(_ context.Context, request AIRequest) (string, error) {
	a.requests = append(a.requests, request)
	if len(a.responses) == 0 {
		return `{"action":"pass"}`, nil
	}
	response := a.responses[0]
	a.responses = a.responses[1:]
	return response, nil
}

func newTestService(ai AIClient) (*Service, *fakeWallet, *fakeInvites) {
	wallet := &fakeWallet{balances: map[string]int{}}
	invites := &fakeInvites{}
	service := New(NewMemoryStore(), wallet, invites, ai)
	service.Random = fixedRandom{}
	service.Now = func() time.Time { return time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC) }
	return service, wallet, invites
}

func TestCreateInviteAndJoin(t *testing.T) {
	ctx := context.Background()
	service, _, invites := newTestService(nil)
	host := Player{UserID: "host", Name: "Host", ChatID: 1, MessageID: 10}
	lobby, err := service.CreateGame(ctx, host, 10)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := service.MintInvite(ctx, lobby.GameID, host.UserID)
	if err != nil {
		t.Fatal(err)
	}
	joined, err := service.JoinInvite(ctx, invite.ID, invite.Token, Player{
		UserID: "friend", Name: "Friend", ChatID: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(joined.Players) != 2 || joined.Players[1].Name != "Friend" {
		t.Fatalf("players=%+v", joined.Players)
	}
	if len(invites.accepted) != 1 || invites.accepted[0] != "friend" {
		t.Fatalf("accepted=%v", invites.accepted)
	}
}

func TestReadyPlayersReserveMinimumOfferedStakeOnce(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	host := Player{UserID: "host", Name: "Host", ChatID: 1, MessageID: 10}
	lobby, err := service.CreateGame(ctx, host, 10)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := service.MintInvite(ctx, lobby.GameID, host.UserID)
	if err != nil {
		t.Fatal(err)
	}
	for i, player := range []Player{
		{UserID: "friend1", Name: "Friend 1", ChatID: 2, MessageID: 20},
		{UserID: "friend2", Name: "Friend 2", ChatID: 3, MessageID: 30},
	} {
		if _, err = service.JoinInvite(ctx, invite.ID, invite.Token, player); err != nil {
			t.Fatalf("join friend %d: %v", i+1, err)
		}
	}
	for userID, offer := range map[string]int{
		"host": 50, "friend1": 25, "friend2": 100,
	} {
		if _, err = service.SetPlayerStake(ctx, lobby.GameID, userID, offer); err != nil {
			t.Fatalf("offer %s: %v", userID, err)
		}
	}
	for _, userID := range []string{"host", "friend1", "friend2"} {
		lobby, err = service.SetReady(ctx, lobby.GameID, userID, true)
		if err != nil {
			t.Fatalf("ready %s: %v", userID, err)
		}
	}
	if lobby.StakeCoins != 25 {
		t.Fatalf("agreed stake=%d, want minimum offer 25", lobby.StakeCoins)
	}
	if len(wallet.stakes) != 3 {
		t.Fatalf("stake calls=%+v", wallet.stakes)
	}
	for _, call := range wallet.stakes {
		if call.amount != 25 || !strings.Contains(call.key, ":reserve:") {
			t.Fatalf("unexpected reserve call %+v", call)
		}
	}
	for _, player := range lobby.Players {
		if !player.Ready || !player.Reserved {
			t.Fatalf("player not committed: %+v", player)
		}
	}
	if _, err = service.StartGame(ctx, lobby.GameID, host.UserID); err != nil {
		t.Fatal(err)
	}
	if len(wallet.stakes) != 3 {
		t.Fatalf("game start debited wallets again: %+v", wallet.stakes)
	}
}

func TestStartAdvancesAIWithValidationRetry(t *testing.T) {
	ctx := context.Background()
	ai := &scriptedAI{responses: []string{
		`{"action":"play:sA"}`,
		`{"action":"pass"}`,
	}}
	service, _, _ := newTestService(ai)
	host := Player{UserID: "host", Name: "Host", ChatID: 1, MessageID: 10}
	lobby, err := service.CreateGame(ctx, host, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerAI, ModelHaiku); err != nil {
		t.Fatal(err)
	}
	if _, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = service.SetReady(ctx, lobby.GameID, host.UserID, true); err != nil {
		t.Fatal(err)
	}
	view, err := service.StartGame(ctx, lobby.GameID, host.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if view.Phase != string(preferans.PhaseBidding) || view.Turn != "Host" {
		t.Fatalf("phase=%s turn=%s", view.Phase, view.Turn)
	}
	if len(ai.requests) != 2 {
		t.Fatalf("AI calls=%d, want retry", len(ai.requests))
	}
	if !strings.Contains(ai.requests[1].Prompt, "Previous attempt failed") {
		t.Fatalf("retry prompt lacks validation hint:\n%s", ai.requests[1].Prompt)
	}
	if ai.requests[0].Model != ModelHaiku.APIModel() {
		t.Fatalf("model=%s", ai.requests[0].Model)
	}
}

func TestAIThreeIllegalMovesFallsBackToLegalRandomMove(t *testing.T) {
	ai := &scriptedAI{responses: []string{
		`{"action":"play:sA"}`,
		`{"action":"play:sA"}`,
		`{"action":"play:sA"}`,
	}}
	service, _, _ := newTestService(ai)
	engine, _ := preferans.NewGame(preferans.Deck(), 10, 100)
	record := GameRecord{
		ID: "g1", HostUserID: "host", Started: true, Engine: engine, PointsPerCoin: 10,
		Players: []Player{
			{UserID: "host", Kind: PlayerHuman},
			{UserID: "robot:haiku", Kind: PlayerAI, AIModel: ModelHaiku},
			{UserID: "robot:random", Kind: PlayerRandom},
		},
	}
	action, warning, err := service.chooseAIAction(context.Background(), record, engine.Current)
	if err != nil {
		t.Fatal(err)
	}
	if err = engine.ValidateAction(engine.Current, action); err != nil {
		t.Fatalf("fallback action is illegal: %v", err)
	}
	if warning.Empty() {
		t.Fatal("expected an AI fallback warning")
	}
	if warning.Code != AIWarningInvalidResponses ||
		warning.Model != ModelHaiku ||
		warning.Attempts != maxAIValidationAttempts ||
		warning.TransportFailures != 0 {
		t.Fatalf("structured invalid-response warning = %+v", warning)
	}
}

func TestAIFallbackWarningSurvivesAdjacentRobotAndClearsAfterHumanProgress(t *testing.T) {
	ctx := context.Background()
	ai := &scriptedAI{responses: []string{
		`{"action":"play:sA"}`,
		`{"action":"play:sA"}`,
		`{"action":"play:sA"}`,
	}}
	service, _, _ := newTestService(ai)
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	record := GameRecord{
		ID: "warning-chain", HostUserID: "human", Started: true,
		Lifecycle: LifecycleActive, PointsPerCoin: 10, Engine: engine,
		Players: []Player{
			{UserID: "human", Name: "Human", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "robot:haiku", Name: "Haiku", Kind: PlayerAI, AIModel: ModelHaiku, MaxStakeCoins: 100},
			{UserID: "robot:random", Name: "Random", Kind: PlayerRandom, MaxStakeCoins: 100},
		},
	}
	if err = service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	if err = service.advanceRobots(ctx, record.ID); err != nil {
		t.Fatal(err)
	}
	progressed, err := service.Store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if progressed.Engine.Current != 0 || len(progressed.Engine.Auction.History) != 2 {
		t.Fatalf("robot chain did not stop at human: %+v", progressed.Engine.Auction)
	}
	if progressed.LastAIWarningData == nil ||
		progressed.LastAIWarningData.Code != AIWarningInvalidResponses {
		t.Fatalf("adjacent successful robot erased fallback warning: %+v",
			progressed.LastAIWarningData)
	}
	humanView, err := viewFor(progressed, "human")
	if err != nil {
		t.Fatal(err)
	}
	if humanView.LastAIWarning == nil {
		t.Fatal("fallback warning is not visible on the human turn")
	}

	if _, err = service.Store.Update(ctx, record.ID, func(current *GameRecord) error {
		current.Players[1].Kind = PlayerHuman
		current.Players[2].Kind = PlayerHuman
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Act(
		ctx,
		record.ID,
		"human",
		string(preferans.ActionPass),
		progressed.TurnNonce,
	); err != nil {
		t.Fatal(err)
	}
	acknowledged, err := service.Store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if acknowledged.LastAIWarning != "" || acknowledged.LastAIWarningData != nil {
		t.Fatalf("human progress did not clear bounded warning: legacy=%q structured=%+v",
			acknowledged.LastAIWarning, acknowledged.LastAIWarningData)
	}
}

func TestFinishedGameSettlesHumansWithIdempotencyKeys(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	engine := preferans.Game{Phase: preferans.PhaseFinished, PoolTarget: 10}
	engine.Scores[0].Whists[1] = 20
	record := GameRecord{
		ID: "g1", HostUserID: "a", Started: true, PointsPerCoin: 10,
		StakeCoins: 50, StakeReserved: [3]bool{true, true, false}, Engine: engine,
		Players: []Player{
			{UserID: "a", Name: "A", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
			{UserID: "b", Name: "B", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
			{UserID: "robot", Name: "Robot", Kind: PlayerRandom, MaxStakeCoins: 100, Ready: true},
		},
		CreatedAt: service.Now(), UpdatedAt: service.Now(),
	}
	wallet.balances["a"], wallet.balances["b"] = 100, 100
	if err := service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	if err := service.settleFinishedGame(ctx, record); err != nil {
		t.Fatal(err)
	}
	if len(wallet.stakes) != 0 {
		t.Fatalf("final resolution must not debit wallets: %+v", wallet.stakes)
	}
	if len(wallet.awards) != 2 ||
		wallet.awards[0].userID != "a" || wallet.awards[0].amount != 52 ||
		wallet.awards[1].userID != "b" || wallet.awards[1].amount != 48 {
		t.Fatalf("awards=%+v", wallet.awards)
	}
	wantKey := "preferans:g1:payout:a"
	if wallet.awards[0].key != wantKey {
		t.Fatalf("award key=%q want %q", wallet.awards[0].key, wantKey)
	}
}

func TestFinishedGameDoesNotCapHouseBackedRobotLoss(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	engine := preferans.Game{Phase: preferans.PhaseFinished, PoolTarget: 10}
	// Final points are [-5, +20, -15]. The robot's 15-coin loss exceeds the
	// 10-coin human stake, but it is house-backed and must not scale down the
	// second human's valid 20-coin win.
	engine.Scores[1].Whists[0] = 5
	engine.Scores[1].Whists[2] = 15
	record := GameRecord{
		ID: "house-backed-loss", HostUserID: "a", Started: true, PointsPerCoin: 1,
		StakeCoins: 10, StakeReserved: [3]bool{true, true, false}, Engine: engine,
		Players: []Player{
			{UserID: "a", Name: "A", Kind: PlayerHuman, MaxStakeCoins: 10, Ready: true},
			{UserID: "b", Name: "B", Kind: PlayerHuman, MaxStakeCoins: 10, Ready: true},
			{UserID: "robot", Name: "Robot", Kind: PlayerRandom, MaxStakeCoins: 10, Ready: true},
		},
		CreatedAt: service.Now(), UpdatedAt: service.Now(),
	}
	if err := service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	if err := service.settleFinishedGame(ctx, record); err != nil {
		t.Fatal(err)
	}

	settled, err := service.Store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantDeltas := [3]int{-5, 20, -15}
	if settled.CoinDeltas != wantDeltas {
		t.Fatalf("coin deltas = %v, want %v", settled.CoinDeltas, wantDeltas)
	}
	if len(wallet.awards) != 2 ||
		wallet.awards[0].amount != 5 ||
		wallet.awards[1].amount != 30 {
		t.Fatalf("human payouts = %+v, want stake-adjusted awards 5 and 30", wallet.awards)
	}
}

func TestBetweenDealsNeverTouchesWallet(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	engine := preferans.Game{Phase: preferans.PhaseBetweenDeals, Deal: 3, PoolTarget: 10}
	engine.Scores[0].Whists[1] = 35
	record := GameRecord{
		ID: "g1", HostUserID: "a", Started: true, PointsPerCoin: 10,
		StakeCoins: 50, StakeReserved: [3]bool{true, true, true}, Engine: engine,
		Players: []Player{
			{UserID: "a", Name: "A", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
			{UserID: "b", Name: "B", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
			{UserID: "c", Name: "C", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
		},
		CreatedAt: service.Now(), UpdatedAt: service.Now(),
	}
	wallet.balances["a"], wallet.balances["b"] = 100, 100
	if err := service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	if err := service.advanceRobots(ctx, record.ID); err != nil {
		t.Fatal(err)
	}
	if len(wallet.stakes) != 0 {
		t.Fatalf("between-deal wallet debits=%+v", wallet.stakes)
	}
	if len(wallet.awards) != 0 {
		t.Fatalf("between-deal wallet credits=%+v", wallet.awards)
	}
}

func TestTurnTimerUsesNonceAndAppliesValidatedAWOLMove(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	service.Now = func() time.Time { return now }
	scheduler := &fakeTimeoutScheduler{}
	service.Scheduler = scheduler
	engine, err := preferans.NewGame(preferans.Deck(), 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	record := GameRecord{
		ID: "timed", HostUserID: "p0", Started: true, PointsPerCoin: 10,
		StakeCoins: 50, StakeReserved: [3]bool{true, true, true},
		MoveTimeout: 30, AWOLStrategy: AWOLWorst, Engine: engine,
		Players: []Player{
			{UserID: "p0", Name: "P0", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
			{UserID: "p1", Name: "P1", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
			{UserID: "p2", Name: "P2", Kind: PlayerHuman, MaxStakeCoins: 50, Ready: true},
		},
		CreatedAt: now, UpdatedAt: now,
	}
	wallet.balances["p0"], wallet.balances["p1"], wallet.balances["p2"] = 100, 100, 100
	if err = service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	if err = service.armTurnTimer(ctx, record.ID); err != nil {
		t.Fatal(err)
	}
	if len(scheduler.jobs) != 1 {
		t.Fatalf("scheduled jobs=%d", len(scheduler.jobs))
	}
	job := scheduler.jobs[0]
	if err = service.RunTurnTimeout(ctx, record.ID, job.nonce); err != nil {
		t.Fatal(err)
	}
	before, _ := service.Store.Get(ctx, record.ID)
	if len(before.Engine.Auction.History) != 0 {
		t.Fatal("early timeout must not move")
	}
	if len(scheduler.jobs) != 2 ||
		scheduler.jobs[1].nonce != job.nonce ||
		!scheduler.jobs[1].dueAt.Equal(job.dueAt) {
		t.Fatalf("early timeout was not rescheduled for its durable deadline: %+v",
			scheduler.jobs)
	}

	now = job.dueAt
	if err = service.RunTurnTimeout(ctx, record.ID, job.nonce); err != nil {
		t.Fatal(err)
	}
	after, _ := service.Store.Get(ctx, record.ID)
	if len(after.Engine.Auction.History) != 1 ||
		after.Engine.Auction.History[0].Action.Type != preferans.ActionPass {
		t.Fatalf("AWOL action=%+v", after.Engine.Auction.History)
	}
	if after.LastAutoMove == "" {
		t.Fatal("missing visible auto-move notice")
	}
	if after.LastAutoMoveData == nil ||
		after.LastAutoMoveData.PlayerName != "P1" ||
		after.LastAutoMoveData.Action.Type != preferans.ActionPass {
		t.Fatalf("structured automatic move = %+v", after.LastAutoMoveData)
	}
	if after.TurnNonce == job.nonce {
		t.Fatal("turn nonce was not invalidated")
	}
	historyLen := len(after.Engine.Auction.History)
	if err = service.RunTurnTimeout(ctx, record.ID, job.nonce); err != nil {
		t.Fatal(err)
	}
	afterStale, _ := service.Store.Get(ctx, record.ID)
	if len(afterStale.Engine.Auction.History) != historyLen {
		t.Fatal("stale timeout moved again")
	}
}
