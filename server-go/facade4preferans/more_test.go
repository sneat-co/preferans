// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTypesAndValidation(t *testing.T) {
	// AIModel APIModel
	assert.Equal(t, "claude-haiku-4-5", ModelHaiku.APIModel())
	assert.Equal(t, "claude-sonnet-4-6", ModelSonnet.APIModel())
	assert.Equal(t, "claude-opus-4-8", ModelOpus.APIModel())
	assert.Equal(t, "claude-haiku-4-5", AIModel("").APIModel())

	// AutoMoveNotice Valid
	assert.False(t, AutoMoveNotice{PlayerName: "", Action: preferans.Action{Type: preferans.ActionPass}}.Valid())
	assert.False(t, AutoMoveNotice{PlayerName: "Alice", Action: preferans.Action{Type: "invalid"}}.Valid())
	assert.True(t, AutoMoveNotice{PlayerName: "Alice", Action: preferans.Action{Type: preferans.ActionPass}}.Valid())

	// AIWarning Valid & Empty
	wEmpty := AIWarning{}
	assert.True(t, wEmpty.Empty())
	assert.False(t, wEmpty.Valid())

	assert.True(t, AIWarning{Code: AIWarningFallback}.Valid())
	assert.False(t, AIWarning{Code: AIWarningInvalidResponses, Attempts: 0}.Valid())
	assert.True(t, AIWarning{Code: AIWarningInvalidResponses, Attempts: 1}.Valid())

	assert.False(t, AIWarning{Code: AIWarningTransportFailures, Attempts: 0, TransportFailures: 1}.Valid())
	assert.False(t, AIWarning{Code: AIWarningTransportFailures, Attempts: 2, TransportFailures: 3}.Valid())
	assert.True(t, AIWarning{Code: AIWarningTransportFailures, Attempts: 2, TransportFailures: 2}.Valid())

	// Lifecycle, Reservation, Settlement Valid
	assert.True(t, GameLifecycle("").Valid())
	assert.True(t, LifecycleActive.Valid())
	assert.False(t, GameLifecycle("bad").Valid())

	assert.True(t, ReservationStatus("").Valid())
	assert.True(t, ReservationReserved.Valid())
	assert.False(t, ReservationStatus("bad").Valid())

	assert.True(t, SettlementStatus("").Valid())
	assert.True(t, SettlementSettled.Valid())
	assert.False(t, SettlementStatus("bad").Valid())

	// GameRecord Validate branches
	rec := GameRecord{
		ID:                 "game1",
		HostUserID:         "host",
		Lifecycle:          LifecycleLobby,
		ReservationStatus:  ReservationOpen,
		SettlementStatus:   SettlementNone,
		PointsPerCoin:      10,
		StakeCoins:         50,
		IntendedStakeCoins: 50,
		Players: []Player{
			{UserID: "host", Name: "Host", MaxStakeCoins: 50, HandLayout: HandLayoutBySuit, Locale: "en"},
		},
	}
	require.NoError(t, rec.Validate())

	// Bad ID / Host / Players
	bad := rec
	bad.ID = ""
	assert.Error(t, bad.Validate())
	bad = rec
	bad.HostUserID = ""
	assert.Error(t, bad.Validate())
	bad = rec
	bad.Players = nil
	assert.Error(t, bad.Validate())
	bad = rec
	bad.Players = make([]Player, 4)
	assert.Error(t, bad.Validate())

	// Rates and stakes
	bad = rec
	bad.PointsPerCoin = 0
	assert.ErrorIs(t, bad.Validate(), ErrInvalidRate)
	bad = rec
	bad.StakeCoins = -1
	assert.ErrorIs(t, bad.Validate(), ErrInvalidStake)
	bad = rec
	bad.IntendedStakeCoins = -1
	assert.ErrorIs(t, bad.Validate(), ErrInvalidStake)

	// Statuses
	bad = rec
	bad.Lifecycle = "invalid"
	assert.Error(t, bad.Validate())
	bad = rec
	bad.ReservationStatus = "invalid"
	assert.Error(t, bad.Validate())
	bad = rec
	bad.SettlementStatus = "invalid"
	assert.Error(t, bad.Validate())

	// AIWarningData & AutoMoveData
	bad = rec
	bad.LastAIWarningData = &AIWarning{Code: "invalid"}
	assert.Error(t, bad.Validate())
	bad = rec
	bad.LastAutoMoveData = &AutoMoveNotice{PlayerName: ""}
	assert.Error(t, bad.Validate())

	// Player validation
	bad = rec
	bad.Players = []Player{{UserID: "host", MaxStakeCoins: 0}}
	assert.ErrorIs(t, bad.Validate(), ErrInvalidStake)
	bad = rec
	bad.Players = []Player{{UserID: "host", MaxStakeCoins: 10, HandLayout: "bad"}}
	assert.ErrorIs(t, bad.Validate(), ErrInvalidHandLayout)
	bad = rec
	bad.Players = []Player{{UserID: "host", MaxStakeCoins: 10, HandLayout: HandLayoutBySuit, Locale: "bad"}}
	assert.ErrorIs(t, bad.Validate(), ErrInvalidLocale)

	// Inline invites
	bad = rec
	bad.InlineInvites = make([]InlineInvite, maxInlineInvitesPerGame+1)
	assert.Error(t, bad.Validate())

	bad = rec
	bad.InlineInvites = []InlineInvite{{InviteID: "", InlineMessageID: "msg1", Locale: "en"}}
	assert.Error(t, bad.Validate())
	bad = rec
	bad.InlineInvites = []InlineInvite{{InviteID: "inv1", InlineMessageID: "", Locale: "en"}}
	assert.Error(t, bad.Validate())
	bad = rec
	bad.InlineInvites = []InlineInvite{{InviteID: "inv1", InlineMessageID: "msg1", Locale: "bad"}}
	assert.ErrorIs(t, bad.Validate(), ErrInvalidLocale)
	bad = rec
	bad.InlineInvites = []InlineInvite{
		{InviteID: "inv1", InlineMessageID: "msg1", Locale: "en"},
		{InviteID: "inv2", InlineMessageID: "msg1", Locale: "en"},
	}
	assert.Error(t, bad.Validate()) // duplicate inline message

	// Timers
	bad = rec
	bad.MoveTimeout = 10
	assert.ErrorIs(t, bad.Validate(), ErrInvalidTimer)
	bad = rec
	bad.MoveTimeout = 700
	assert.ErrorIs(t, bad.Validate(), ErrInvalidTimer)
	bad = rec
	bad.AWOLStrategy = "bad"
	assert.ErrorIs(t, bad.Validate(), ErrInvalidTimer)
}

func TestMemoryStoreEdgeCases(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	// Not found
	_, err := store.Get(ctx, "nonexistent")
	assert.ErrorIs(t, err, ErrGameNotFound)

	_, err = store.Update(ctx, "nonexistent", func(*GameRecord) error { return nil })
	assert.ErrorIs(t, err, ErrGameNotFound)

	rec := GameRecord{
		ID:         "g1",
		HostUserID: "host",
		Engine: preferans.Game{
			LastDeal: &preferans.DealSummary{Deal: 1},
		},
		LastAIWarningData: &AIWarning{Code: AIWarningFallback},
		LastAutoMoveData:  &AutoMoveNotice{PlayerName: "Alice", Action: preferans.Action{Type: preferans.ActionPass}},
	}
	require.NoError(t, store.Create(ctx, rec))

	// Duplicate Create
	assert.ErrorIs(t, store.Create(ctx, rec), ErrConcurrentUpdate)

	// Update error
	_, err = store.Update(ctx, "g1", func(*GameRecord) error {
		return errors.New("update err")
	})
	assert.Error(t, err)

	// Get & clone check
	got, err := store.Get(ctx, "g1")
	require.NoError(t, err)
	assert.NotNil(t, got.Engine.LastDeal)
	assert.NotNil(t, got.LastAIWarningData)
	assert.NotNil(t, got.LastAutoMoveData)
}

func TestCryptoSourceAndNewGameID(t *testing.T) {
	cs := cryptoSource{}
	_, err := cs.Intn(0)
	assert.Error(t, err)

	v, err := cs.Intn(5)
	require.NoError(t, err)
	assert.True(t, v >= 0 && v < 5)

	id := newGameID()
	assert.NotEmpty(t, id)
}

func TestSetTimer(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)

	host := Player{UserID: "host", Name: "Host", Kind: PlayerHuman, MessageID: 123, MaxStakeCoins: 10}
	lobby, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)

	// Invalid seconds
	_, err = service.SetTimer(ctx, lobby.GameID, host.UserID, 10, AWOLRandom)
	assert.ErrorIs(t, err, ErrInvalidTimer)

	_, err = service.SetTimer(ctx, lobby.GameID, host.UserID, 601, AWOLRandom)
	assert.ErrorIs(t, err, ErrInvalidTimer)

	// Invalid strategy
	_, err = service.SetTimer(ctx, lobby.GameID, host.UserID, 30, AWOLStrategy("bad"))
	assert.ErrorIs(t, err, ErrInvalidTimer)

	// Scheduler is nil
	_, err = service.SetTimer(ctx, lobby.GameID, host.UserID, 30, AWOLRandom)
	assert.ErrorIs(t, err, ErrTimerUnavailable)

	// Set scheduler
	service.Scheduler = &fakeTimeoutScheduler{}

	// Not host
	_, err = service.SetTimer(ctx, lobby.GameID, "other", 30, AWOLRandom)
	assert.ErrorIs(t, err, ErrNotHost)

	// Success with default strategy (AWOLRandom)
	view, err := service.SetTimer(ctx, lobby.GameID, host.UserID, 30, "")
	require.NoError(t, err)
	assert.Equal(t, 30, view.MoveTimeout)
}

func TestServiceEdgeCases(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	host := Player{UserID: "host", Name: "Host", Kind: PlayerHuman, MessageID: 123, MaxStakeCoins: 10}
	lobby, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)

	// AddRobot errors
	_, err = service.AddRobot(ctx, "nonexistent", host.UserID, PlayerAI, ModelHaiku)
	assert.ErrorIs(t, err, ErrGameNotFound)

	_, err = service.AddRobot(ctx, lobby.GameID, "other", PlayerRandom, "")
	assert.ErrorIs(t, err, ErrNotHost)

	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerKind("bad"), "")
	assert.Error(t, err)

	// Add 2 robots to fill lobby
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	require.NoError(t, err)
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	require.NoError(t, err)

	// Lobby full
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	assert.ErrorIs(t, err, ErrLobbyFull)

	// RemoveLastRobot errors & success
	_, err = service.RemoveLastRobot(ctx, "nonexistent", host.UserID)
	assert.ErrorIs(t, err, ErrGameNotFound)
	_, err = service.RemoveLastRobot(ctx, lobby.GameID, "other")
	assert.ErrorIs(t, err, ErrNotHost)

	_, err = service.RemoveLastRobot(ctx, lobby.GameID, host.UserID)
	require.NoError(t, err) // 1 robot left
	_, err = service.RemoveLastRobot(ctx, lobby.GameID, host.UserID)
	require.NoError(t, err) // 0 robots left
	_, err = service.RemoveLastRobot(ctx, lobby.GameID, host.UserID)
	assert.Error(t, err) // no robots to remove

	// SetPointsPerCoin
	_, err = service.SetPointsPerCoin(ctx, lobby.GameID, host.UserID, 0)
	assert.ErrorIs(t, err, ErrInvalidRate)
	_, err = service.SetPointsPerCoin(ctx, lobby.GameID, "other", 20)
	assert.ErrorIs(t, err, ErrNotHost)
	viewRate, err := service.SetPointsPerCoin(ctx, lobby.GameID, host.UserID, 20)
	require.NoError(t, err)
	assert.Equal(t, 20, viewRate.PointsPerCoin)

	// MintInvite & JoinInvite
	_, err = service.MintInvite(ctx, "nonexistent", host.UserID)
	assert.ErrorIs(t, err, ErrGameNotFound)
	_, err = service.MintInvite(ctx, lobby.GameID, "other")
	assert.ErrorIs(t, err, ErrNotHost)

	inv, err := service.MintInvite(ctx, lobby.GameID, host.UserID)
	require.NoError(t, err)

	_, err = service.JoinInvite(ctx, inv.ID, "badtoken", Player{UserID: "p2"})
	assert.Error(t, err)

	// Join same user twice
	_, err = service.JoinInvite(ctx, inv.ID, inv.Token, host)
	assert.ErrorIs(t, err, ErrAlreadyJoined)

	// ResolveInviteShare
	_, _, err = service.ResolveInviteShare(ctx, inv.ID, "other")
	assert.Error(t, err)
	_, _, err = service.ResolveInviteShare(ctx, inv.ID, host.UserID)
	require.NoError(t, err)

	// RegisterInviteInlineMessage
	_, err = service.RegisterInviteInlineMessage(ctx, inv.ID, "other", "inline1", "en")
	assert.Error(t, err)
	_, err = service.RegisterInviteInlineMessage(ctx, inv.ID, host.UserID, "inline1", "en")
	require.NoError(t, err)

	// SetPlayerMessage
	_, err = service.SetPlayerMessage(ctx, lobby.GameID, "other", 100, 200, "en")
	assert.ErrorIs(t, err, ErrPlayerNotFound)
	_, err = service.SetPlayerMessage(ctx, lobby.GameID, host.UserID, 100, 200, "en")
	require.NoError(t, err)

	// SetHandLayout
	_, err = service.SetHandLayout(ctx, lobby.GameID, "other", HandLayoutBySuit)
	assert.ErrorIs(t, err, ErrPlayerNotFound)
	_, err = service.SetHandLayout(ctx, lobby.GameID, host.UserID, "invalid")
	assert.ErrorIs(t, err, ErrInvalidHandLayout)
	viewLayout, err := service.SetHandLayout(ctx, lobby.GameID, host.UserID, HandLayoutSingleRow)
	require.NoError(t, err)
	assert.Equal(t, HandLayoutSingleRow, viewLayout.HandLayout)

	// StartGame checks
	_, err = service.StartGame(ctx, lobby.GameID, "other")
	assert.ErrorIs(t, err, ErrNotHost)
	_, err = service.StartGame(ctx, lobby.GameID, host.UserID)
	assert.ErrorIs(t, err, ErrNeedThreePlayers)

	// Add robots to make 3 players
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	require.NoError(t, err)
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	require.NoError(t, err)

	// Host wallet balance check and ready
	wallet.balances[host.UserID] = 500
	_, err = service.SetReady(ctx, lobby.GameID, host.UserID, true)
	require.NoError(t, err)

	viewStart, err := service.StartGame(ctx, lobby.GameID, host.UserID)
	require.NoError(t, err)
	assert.Equal(t, string(LifecycleActive), string(viewStart.Lifecycle))

	// StartGame already started is idempotent
	viewIdempotent, err := service.StartGame(ctx, lobby.GameID, host.UserID)
	require.NoError(t, err)
	assert.Equal(t, string(LifecycleActive), string(viewIdempotent.Lifecycle))

	// Act errors
	_, err = service.Act(ctx, "nonexistent", host.UserID, "pass", 1)
	assert.ErrorIs(t, err, ErrGameNotFound)
	_, err = service.Act(ctx, lobby.GameID, "other", "pass", 1)
	assert.ErrorIs(t, err, ErrPlayerNotFound)
	_, err = service.Act(ctx, lobby.GameID, host.UserID, "pass", 999)
	assert.ErrorIs(t, err, ErrStaleAction)
}

func TestStakesAndLifecycleBranches(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)
	host := Player{UserID: "host", Name: "Host", MaxStakeCoins: 10, ChatID: 1, MessageID: 1}
	lobby, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)

	wallet.balances["other"] = 100
	wallet.balances[host.UserID] = 100

	// SetPlayerStake
	_, err = service.SetPlayerStake(ctx, lobby.GameID, "other", 50)
	assert.ErrorIs(t, err, ErrPlayerNotFound)

	_, err = service.SetPlayerStake(ctx, lobby.GameID, host.UserID, 50)
	require.NoError(t, err)

	// SetReady with fewer than 3 players
	_, err = service.SetReady(ctx, lobby.GameID, host.UserID, true)
	assert.ErrorIs(t, err, ErrNeedThreePlayers)

	// Add 2 robots
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	require.NoError(t, err)
	_, err = service.AddRobot(ctx, lobby.GameID, host.UserID, PlayerRandom, "")
	require.NoError(t, err)

	// SetReady
	_, err = service.SetReady(ctx, lobby.GameID, "other", true)
	assert.ErrorIs(t, err, ErrPlayerNotFound)

	_, err = service.SetReady(ctx, lobby.GameID, host.UserID, true)
	require.NoError(t, err)
	_, err = service.SetReady(ctx, lobby.GameID, host.UserID, false)
	assert.ErrorIs(t, err, ErrNotInLobby)

	// Create fresh lobby for CancelGame
	lobby2, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)

	// CancelGame
	_, err = service.CancelGame(ctx, lobby2.GameID, "other")
	assert.ErrorIs(t, err, ErrNotHost)

	_, err = service.CancelGame(ctx, lobby2.GameID, host.UserID)
	require.NoError(t, err)

	// CancelGame idempotent on cancelled
	_, err = service.CancelGame(ctx, lobby2.GameID, host.UserID)
	require.NoError(t, err)

	// CancelGame on started game returns ErrNotInLobby
	_, err = service.CancelGame(ctx, lobby.GameID, host.UserID)
	assert.ErrorIs(t, err, ErrNotInLobby)

	// RetryReservation when game not found
	assert.Error(t, service.RetryReservation(ctx, "nonexistent"))

	// scheduleCurrentActiveGameExpiry
	assert.NoError(t, service.scheduleCurrentActiveGameExpiry(ctx, lobby.GameID))

	// RunLobbyExpiry
	assert.ErrorIs(t, service.RunLobbyExpiry(ctx, "nonexistent", time.Now()), ErrGameNotFound)

	// RunActiveGameExpiry
	assert.ErrorIs(t, service.RunActiveGameExpiry(ctx, "nonexistent", 0, time.Now()), ErrGameNotFound)
}

func TestRobotsAndAIExtras(t *testing.T) {
	ctx := context.Background()
	ai := &scriptedAI{responses: []string{`{"action":"unknown"}`}}
	service, _, _ := newTestService(ai)

	// parseAIAction tests
	_, err := parseAIAction(`{bad json`)
	assert.Error(t, err)

	actID, err := parseAIAction(`{"action":"pass"}`)
	require.NoError(t, err)
	assert.Equal(t, "pass", actID)

	game, err := preferans.NewGame(preferans.Deck(), 10, 10)
	require.NoError(t, err)

	// randomLegalAction
	act, err := service.randomLegalAction(game, game.Current)
	require.NoError(t, err)
	assert.NotEmpty(t, act.ID())

	// randomLegalAction with no legal actions
	gameFinished := game
	gameFinished.Phase = preferans.PhaseFinished
	_, err = service.randomLegalAction(gameFinished, 0)
	assert.Error(t, err)

	// RetrySettlement when not pending
	assert.Error(t, service.RetrySettlement(ctx, "nonexistent"))
}

func TestTimerAWOLActions(t *testing.T) {
	game, err := preferans.NewGame(preferans.Deck(), 10, 10)
	require.NoError(t, err)

	// Bidding -> Pass
	act, err := conservativeAWOLAction(game, game.Current)
	require.NoError(t, err)
	assert.Equal(t, preferans.ActionPass, act.Type)

	// Declaring
	game.Phase = preferans.PhaseDeclaring
	game.Auction.Highest = preferans.GameContract(6, preferans.Spades)
	act, err = conservativeAWOLAction(game, game.Current)
	require.NoError(t, err)
	assert.Equal(t, preferans.ActionDeclare, act.Type)

	// Whisting
	game.Phase = preferans.PhaseWhisting
	game.Declarer = 0
	game.Contract = preferans.GameContract(6, preferans.Spades)
	game.Current = 1
	act, err = conservativeAWOLAction(game, 1)
	require.NoError(t, err)
	assert.Equal(t, preferans.ActionPass, act.Type)

	// WhistMode
	game.Phase = preferans.PhaseWhistMode
	act, err = conservativeAWOLAction(game, 1)
	require.NoError(t, err)
	assert.Equal(t, preferans.ActionOpenWhist, act.Type)

	// Discarding -> lowestCardAction
	game.Phase = preferans.PhaseDiscarding
	game.Current = 0
	game.Hands[0] = []preferans.Card{
		{Suit: preferans.Spades, Rank: preferans.Ace},
		{Suit: preferans.Spades, Rank: preferans.Seven},
	}
	act, err = conservativeAWOLAction(game, 0)
	require.NoError(t, err)
	assert.Equal(t, preferans.Seven, act.Card.Rank)

	// Playing in AllPass -> lowestCardAction
	game.Phase = preferans.PhasePlaying
	game.Contract = preferans.AllPass
	game.Current = 0
	game.CurrentHand = 0
	act, err = conservativeAWOLAction(game, 0)
	require.NoError(t, err)
	assert.Equal(t, preferans.Seven, act.Card.Rank)

	// Playing normal game -> highestCardAction
	game.Contract = preferans.GameContract(6, preferans.Spades)
	act, err = conservativeAWOLAction(game, 0)
	require.NoError(t, err)
	assert.Equal(t, preferans.Ace, act.Card.Rank)

	// Playing in Misere as declarer -> lowestCardAction
	game.Contract = preferans.Misere
	game.Declarer = 0
	act, err = conservativeAWOLAction(game, 0)
	require.NoError(t, err)
	assert.Equal(t, preferans.Seven, act.Card.Rank)

	// No legal action error
	game.Phase = preferans.PhaseFinished
	_, err = conservativeAWOLAction(game, 0)
	assert.Error(t, err)
}

func TestViewHelpersExtra(t *testing.T) {
	// previousLowerBid
	var auction preferans.Auction
	_, _, ok := previousLowerBid(auction)
	assert.False(t, ok)

	auction.Highest = preferans.GameContract(7, preferans.Spades)
	auction.History = []preferans.AuctionCall{
		{Seat: 0, Action: preferans.Action{Type: preferans.ActionBid, Contract: preferans.GameContract(6, preferans.Spades)}},
		{Seat: 1, Action: preferans.Action{Type: preferans.ActionBid, Contract: preferans.GameContract(7, preferans.Spades)}},
	}
	c, seat, ok := previousLowerBid(auction)
	assert.True(t, ok)
	assert.Equal(t, 0, seat)
	assert.Equal(t, preferans.GameContract(6, preferans.Spades), c)

	// publicAuctionActionLabel
	lbl, ok := publicAuctionActionLabel(preferans.Action{Type: preferans.ActionPass})
	assert.True(t, ok)
	assert.Equal(t, "Pass", lbl)

	lbl, ok = publicAuctionActionLabel(preferans.Action{Type: preferans.ActionBid, Contract: preferans.GameContract(6, preferans.Spades)})
	assert.True(t, ok)
	assert.Equal(t, "6♠️", lbl)

	_, ok = publicAuctionActionLabel(preferans.Action{Type: preferans.ActionBid, Contract: preferans.Contract{Kind: "bad"}})
	assert.False(t, ok)

	_, ok = publicAuctionActionLabel(preferans.Action{Type: preferans.ActionWhist})
	assert.False(t, ok)

	// recentDealSummariesForAI
	game := preferans.Game{
		DealHistory: make([]preferans.DealSummary, 7),
	}
	res := recentDealSummariesForAI(game)
	assert.Len(t, res, maxAIPromptDealHistory)

	gameNoHist := preferans.Game{
		LastDeal: &preferans.DealSummary{Deal: 1},
	}
	res = recentDealSummariesForAI(gameNoHist)
	assert.Len(t, res, 1)

	// playerName
	rec := GameRecord{
		Players: []Player{{Name: "Alice"}},
	}
	assert.Equal(t, "Alice", playerName(rec, 0))
	assert.Equal(t, "Seat 2", playerName(rec, 1))
	assert.Equal(t, "Seat 0", playerName(rec, -1))
}

func TestEffectiveLifecycleAndStatuses(t *testing.T) {
	// effectiveLifecycle
	assert.Equal(t, LifecycleActive, effectiveLifecycle(GameRecord{Lifecycle: LifecycleActive}))

	var rec GameRecord
	assert.Equal(t, LifecycleLobby, effectiveLifecycle(rec))

	rec.Started = true
	assert.Equal(t, LifecycleActive, effectiveLifecycle(rec))

	rec.Engine.Phase = preferans.PhaseFinished
	assert.Equal(t, LifecycleFinished, effectiveLifecycle(rec))

	// effectiveReservationStatus
	assert.Equal(t, ReservationReserved, effectiveReservationStatus(GameRecord{ReservationStatus: ReservationReserved}))

	var rRec GameRecord
	assert.Equal(t, ReservationOpen, effectiveReservationStatus(rRec))

	rRec.StakeCoins = 10
	assert.Equal(t, ReservationReserved, effectiveReservationStatus(rRec))

	rRec.StakeCoins = 0
	rRec.StakeReserved[0] = true
	assert.Equal(t, ReservationReserving, effectiveReservationStatus(rRec))

	// effectiveSettlementStatus
	assert.Equal(t, SettlementSettled, effectiveSettlementStatus(GameRecord{SettlementStatus: SettlementSettled}))

	var sRec GameRecord
	assert.Equal(t, SettlementNone, effectiveSettlementStatus(sRec))

	sRec.Settled = true
	assert.Equal(t, SettlementSettled, effectiveSettlementStatus(sRec))
}

func TestHumanViewsAndLobbyHost(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)

	// HumanViews nonexistent
	_, err := service.HumanViews(ctx, "nonexistent")
	assert.ErrorIs(t, err, ErrGameNotFound)

	host := Player{UserID: "host", Name: "Host", Kind: PlayerHuman, MessageID: 123, MaxStakeCoins: 10}
	lobby, err := service.CreateGame(ctx, host, 10)
	require.NoError(t, err)

	views, err := service.HumanViews(ctx, lobby.GameID)
	require.NoError(t, err)
	assert.Len(t, views, 1)

	// requireLobbyHost & requireMutableLobbyHost
	rec := GameRecord{Lifecycle: LifecycleActive}
	assert.ErrorIs(t, requireLobbyHost(&rec, "host"), ErrGameClosed)

	rec.Lifecycle = LifecycleLobby
	rec.HostUserID = "other"
	assert.ErrorIs(t, requireLobbyHost(&rec, "host"), ErrNotHost)

	rec.HostUserID = "host"
	require.NoError(t, requireLobbyHost(&rec, "host"))

	rec.ReservationStatus = ReservationReserved
	assert.ErrorIs(t, requireMutableLobbyHost(&rec, "host"), ErrStakeLocked)

	// aiModelName
	assert.Equal(t, "AI", aiModelName(""))
	assert.Equal(t, "Haiku", aiModelName(ModelHaiku))
}

func TestResumeGameBranches(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service, wallet, _ := newTestService(nil)
	service.Now = func() time.Time { return now }

	// Not started
	rec := GameRecord{
		ID:        "g_not_started",
		Started:   false,
		Lifecycle: LifecycleLobby,
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	require.NoError(t, service.ResumeGame(ctx, "g_not_started"))

	// Expired with GameInactivity -> RetryRefund
	recExp := GameRecord{
		ID:                "g_exp",
		Started:           true,
		Lifecycle:         LifecycleExpired,
		CloseReason:       CloseReasonGameInactivity,
		ReservationStatus: ReservationRefunding,
		StakeCoins:        20,
		StakeReserved:     [3]bool{true, true, true},
		Players: []Player{
			{UserID: "p1", Kind: PlayerHuman, MaxStakeCoins: 20},
		},
	}
	require.NoError(t, service.Store.Create(ctx, recExp))
	require.NoError(t, service.ResumeGame(ctx, "g_exp"))

	// Expired with other reason -> nil
	recExpOther := recExp
	recExpOther.ID = "g_exp_other"
	recExpOther.CloseReason = CloseReasonLobbyExpired
	require.NoError(t, service.Store.Create(ctx, recExpOther))
	require.NoError(t, service.ResumeGame(ctx, "g_exp_other"))

	// Finished with Engine finished but not settled -> RetrySettlement
	engine, err := preferans.NewGame(preferans.Deck(), 10, 10)
	require.NoError(t, err)
	engine.Phase = preferans.PhaseFinished
	recFin := GameRecord{
		ID:               "g_fin",
		Started:          true,
		Lifecycle:        LifecycleFinished,
		SettlementStatus: SettlementPending,
		Engine:           engine,
		StakeCoins:       20,
		StakeReserved:    [3]bool{true, true, true},
		Players: []Player{
			{UserID: "p1", Kind: PlayerHuman},
			{UserID: "p2", Kind: PlayerHuman},
			{UserID: "p3", Kind: PlayerHuman},
		},
	}
	require.NoError(t, service.Store.Create(ctx, recFin))
	require.NoError(t, service.ResumeGame(ctx, "g_fin"))

	// Finished and settled -> nil
	recFinSettled := recFin
	recFinSettled.ID = "g_fin_settled"
	recFinSettled.Settled = true
	require.NoError(t, service.Store.Create(ctx, recFinSettled))
	require.NoError(t, service.ResumeGame(ctx, "g_fin_settled"))

	// Cancelled -> nil
	recCanc := GameRecord{
		ID:        "g_canc",
		Started:   true,
		Lifecycle: LifecycleCancelled,
	}
	require.NoError(t, service.Store.Create(ctx, recCanc))
	require.NoError(t, service.ResumeGame(ctx, "g_canc"))

	_ = wallet
}

func TestLifecycleExpiryAndRefundBranches(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service, wallet, _ := newTestService(nil)
	service.Now = func() time.Time { return now }

	// expireLobbyIfDue
	assert.ErrorIs(t, service.expireLobbyIfDue(ctx, "nonexistent"), ErrGameNotFound)

	recLobby := GameRecord{
		ID:             "g_lobby_exp",
		Lifecycle:      LifecycleLobby,
		LobbyExpiresAt: now.Add(-time.Hour),
	}
	require.NoError(t, service.Store.Create(ctx, recLobby))
	require.NoError(t, service.expireLobbyIfDue(ctx, "g_lobby_exp"))

	// expireActiveGameIfDue
	assert.ErrorIs(t, service.expireActiveGameIfDue(ctx, "nonexistent"), ErrGameNotFound)

	recAct := GameRecord{
		ID:              "g_act_exp",
		Started:         true,
		Lifecycle:       LifecycleActive,
		ActiveExpiresAt: now.Add(-time.Hour),
	}
	require.NoError(t, service.Store.Create(ctx, recAct))
	require.NoError(t, service.expireActiveGameIfDue(ctx, "g_act_exp"))

	// RunLobbyExpiry on due lobby
	recLobby2 := GameRecord{
		ID:             "g_lobby2",
		Lifecycle:      LifecycleLobby,
		LobbyExpiresAt: now.Add(-time.Hour),
	}
	require.NoError(t, service.Store.Create(ctx, recLobby2))
	require.NoError(t, service.RunLobbyExpiry(ctx, "g_lobby2", now))

	// RunActiveGameExpiry nonce mismatch vs due
	recAct2 := GameRecord{
		ID:                "g_act2",
		Started:           true,
		Lifecycle:         LifecycleActive,
		ActiveExpiryNonce: 5,
		ActiveExpiresAt:   now.Add(-time.Hour),
	}
	require.NoError(t, service.Store.Create(ctx, recAct2))
	require.NoError(t, service.RunActiveGameExpiry(ctx, "g_act2", 4, now)) // stale nonce -> nil
	require.NoError(t, service.RunActiveGameExpiry(ctx, "g_act2", 5, now)) // due -> expires

	// RetryRefund with wallet Award error
	recRefErr := GameRecord{
		ID:                "g_ref_err",
		Lifecycle:         LifecycleCancelled,
		ReservationStatus: ReservationRefunding,
		StakeCoins:        20,
		StakeReserved:     [3]bool{true, false, false},
		Players: []Player{
			{UserID: "bad_user", Kind: PlayerHuman},
		},
	}
	wallet.balances["bad_user"] = 0
	require.NoError(t, service.Store.Create(ctx, recRefErr))
	// If wallet is normal, refund succeeds
	require.NoError(t, service.RetryRefund(ctx, "g_ref_err"))
}

func TestTimerAndRunTurnTimeoutBranches(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	scheduler := &fakeTimeoutScheduler{}
	service, _, _ := newTestService(nil)
	service.Scheduler = scheduler
	service.Now = func() time.Time { return now }

	// armTurnTimer when disabled
	rec := GameRecord{
		ID:          "g_timer_off",
		Lifecycle:   LifecycleActive,
		MoveTimeout: 0,
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	assert.NoError(t, service.armTurnTimer(ctx, "g_timer_off"))

	// RunTurnTimeout nonce mismatch
	recActive := GameRecord{
		ID:          "g_timer_run",
		Started:     true,
		Lifecycle:   LifecycleActive,
		TurnNonce:   10,
		MoveTimeout: 30,
		Players: []Player{
			{UserID: "p1", Kind: PlayerHuman, Name: "P1"},
			{UserID: "p2", Kind: PlayerHuman, Name: "P2"},
			{UserID: "p3", Kind: PlayerHuman, Name: "P3"},
		},
	}
	engine, err := preferans.NewGame(preferans.Deck(), 10, 10)
	require.NoError(t, err)
	recActive.Engine = engine
	require.NoError(t, service.Store.Create(ctx, recActive))

	// Wrong nonce
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_timer_run", 9))

	// Correct nonce -> applies timeout move!
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_timer_run", 10))

	// armTurnTimer for robot seat (no-op)
	recRobot := recActive
	recRobot.ID = "g_timer_robot"
	recRobot.Engine.Current = 1
	recRobot.Players[1].Kind = PlayerRandom
	require.NoError(t, service.Store.Create(ctx, recRobot))
	assert.NoError(t, service.armTurnTimer(ctx, recRobot.ID))
}

func TestRobotsAndAdvanceBranches(t *testing.T) {
	ctx := context.Background()
	ai := &scriptedAI{responses: []string{`{"action":"pass"}`}}
	service, _, _ := newTestService(ai)

	// chooseAIAction when AI is nil
	serviceNilAI := New(service.Store, nil, nil, nil)
	game, err := preferans.NewGame(preferans.Deck(), 10, 10)
	require.NoError(t, err)
	rec := GameRecord{
		Engine: game,
		Players: []Player{
			{Kind: PlayerHuman},
			{Kind: PlayerAI, AIModel: ModelHaiku},
			{Kind: PlayerHuman},
		},
	}
	_, _, err = serviceNilAI.chooseAIAction(ctx, rec, 1)
	assert.ErrorIs(t, err, ErrAIUnavailable)

	// chooseAIAction with retryable responses falling back to random action
	aiRetry := &scriptedAI{
		responses: []string{`{bad json`, `{"action":"invalid"}`, `{"action":"declare:6s"}`},
	}
	serviceRetry, _, _ := newTestService(aiRetry)
	act, warn, err := serviceRetry.chooseAIAction(ctx, rec, 1)
	require.NoError(t, err)
	assert.NotEmpty(t, act.ID())
	assert.False(t, warn.Empty())
}

func TestViewTalonAndPromptExtras(t *testing.T) {
	// visibleTalon in AllPass
	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)

	game.Contract = preferans.AllPass
	game.Talon = []preferans.Card{{Suit: preferans.Spades, Rank: preferans.Ace}, {Suit: preferans.Hearts, Rank: preferans.King}}
	game.TrickNumber = 0
	talon := visibleTalon(game)
	assert.Len(t, talon, 1)

	game.TrickNumber = 5
	talon = visibleTalon(game)
	assert.Len(t, talon, 2)

	// aiPrompt with defense mode and last tricks
	rec := GameRecord{
		ID:        "g_prompt",
		Started:   true,
		Lifecycle: LifecycleActive,
		Players: []Player{
			{UserID: "p1", Name: "Alice", Kind: PlayerAI},
			{UserID: "p2", Name: "Bob", Kind: PlayerHuman},
			{UserID: "p3", Name: "Carol", Kind: PlayerHuman},
		},
		Engine: game,
	}
	rec.Engine.Phase = preferans.PhasePlaying
	rec.Engine.Contract = preferans.GameContract(6, preferans.Spades)
	rec.Engine.WhistMode = preferans.WhistModeOpen
	rec.Engine.LastTrick = []preferans.PlayedCard{
		{Seat: 0, Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.Ace}},
		{Seat: 1, Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.King}},
		{Seat: 2, Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.Queen}},
	}
	prompt := aiPrompt(rec, 0, []string{"try again"})
	assert.Contains(t, prompt, "Defense mode: open")
	assert.Contains(t, prompt, "Previous attempt failed: try again")
	assert.Contains(t, prompt, "Last completed trick:")
}

func TestActBranches(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)

	// ParseActionID error
	_, err := service.Act(ctx, "g1", "p1", "invalid_action_format", 1)
	assert.Error(t, err)

	// Not started game -> ErrNotInLobby
	rec := GameRecord{
		ID:        "g_act_lobby",
		Lifecycle: LifecycleLobby,
		Players:   []Player{{UserID: "p1", Kind: PlayerHuman}},
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	_, err = service.Act(ctx, "g_act_lobby", "p1", "pass", 0)
	assert.ErrorIs(t, err, ErrNotInLobby)

	// Started but not active -> ErrGameClosed
	rec.ID = "g_act_closed"
	rec.Started = true
	rec.Lifecycle = LifecycleFinished
	require.NoError(t, service.Store.Create(ctx, rec))
	_, err = service.Act(ctx, "g_act_closed", "p1", "pass", 0)
	assert.ErrorIs(t, err, ErrGameClosed)

	// Robot player attempting Act -> ErrPlayerNotFound
	rec.ID = "g_act_robot"
	rec.Started = true
	rec.Lifecycle = LifecycleActive
	rec.Players = []Player{{UserID: "bot", Kind: PlayerRandom}}
	require.NoError(t, service.Store.Create(ctx, rec))
	_, err = service.Act(ctx, "g_act_robot", "bot", "pass", 0)
	assert.ErrorIs(t, err, ErrPlayerNotFound)

	// Apply illegal action -> error
	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)
	rec.ID = "g_act_illegal"
	rec.Engine = game
	rec.Players = []Player{
		{UserID: "p0", Kind: PlayerHuman},
		{UserID: "p1", Kind: PlayerHuman},
		{UserID: "p2", Kind: PlayerHuman},
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	// Current is 1, so p0 acting returns illegal/not turn
	_, err = service.Act(ctx, "g_act_illegal", "p0", "pass", 0)
	assert.Error(t, err)

	// loadView error
	_, err = service.loadView(ctx, "nonexistent", "p0")
	assert.ErrorIs(t, err, ErrGameNotFound)
	_, err = service.loadView(ctx, "g_act_illegal", "unknown_user")
	assert.ErrorIs(t, err, ErrPlayerNotFound)
}

func TestStartReservedGameBranches(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)

	// Game not found
	assert.ErrorIs(t, service.startReservedGame(ctx, "nonexistent"), ErrGameNotFound)

	// Game already started
	rec := GameRecord{
		ID:        "g_start_started",
		Started:   true,
		Lifecycle: LifecycleActive,
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	assert.NoError(t, service.startReservedGame(ctx, "g_start_started"))

	// Not in lobby
	rec.ID = "g_start_closed"
	rec.Started = false
	rec.Lifecycle = LifecycleCancelled
	require.NoError(t, service.Store.Create(ctx, rec))
	assert.ErrorIs(t, service.startReservedGame(ctx, "g_start_closed"), ErrGameClosed)

	// Players not ready / reserved
	rec.ID = "g_start_not_ready"
	rec.Lifecycle = LifecycleLobby
	rec.Players = []Player{
		{UserID: "p1", Kind: PlayerHuman, Ready: false},
		{UserID: "p2", Kind: PlayerHuman, Ready: false},
		{UserID: "p3", Kind: PlayerHuman, Ready: false},
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	assert.ErrorIs(t, service.startReservedGame(ctx, "g_start_not_ready"), ErrPlayerNotReady)

	// ShuffledDeck error
	rec.ID = "g_start_deck_err"
	rec.StakeReserved = [3]bool{true, true, true}
	rec.Players = []Player{
		{UserID: "p1", Kind: PlayerHuman, Ready: true},
		{UserID: "p2", Kind: PlayerHuman, Ready: true},
		{UserID: "p3", Kind: PlayerHuman, Ready: true},
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	serviceFailingDeck := New(service.Store, nil, nil, nil)
	serviceFailingDeck.Random = failingIntnSource{err: errInjected}
	assert.Error(t, serviceFailingDeck.startReservedGame(ctx, "g_start_deck_err"))
}

func TestReserveAgreedStakeBranches(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)

	// Already started
	recStarted := GameRecord{Started: true}
	res, err := service.reserveAgreedStake(ctx, recStarted)
	require.NoError(t, err)
	assert.True(t, res.Started)

	// Not in lobby
	recClosed := GameRecord{Lifecycle: LifecycleCancelled}
	_, err = service.reserveAgreedStake(ctx, recClosed)
	assert.ErrorIs(t, err, ErrGameClosed)

	// Players not ready
	recNotReady := GameRecord{
		Lifecycle: LifecycleLobby,
		Players:   []Player{{Ready: false}},
	}
	_, err = service.reserveAgreedStake(ctx, recNotReady)
	assert.ErrorIs(t, err, ErrPlayerNotReady)

	// Wallet is nil
	recReady := GameRecord{
		ID:        "g_res_ready",
		Lifecycle: LifecycleLobby,
		Players: []Player{
			{UserID: "p1", Kind: PlayerHuman, Ready: true, MaxStakeCoins: 20, ChatID: 1, MessageID: 1},
			{UserID: "p2", Kind: PlayerHuman, Ready: true, MaxStakeCoins: 20, ChatID: 2, MessageID: 2},
			{UserID: "p3", Kind: PlayerHuman, Ready: true, MaxStakeCoins: 20, ChatID: 3, MessageID: 3},
		},
	}
	serviceNilWallet := New(service.Store, nil, nil, nil)
	_, err = serviceNilWallet.reserveAgreedStake(ctx, recReady)
	assert.Error(t, err)

	// Already reserved
	recReserved := recReady
	recReserved.ReservationStatus = ReservationReserved
	res, err = service.reserveAgreedStake(ctx, recReserved)
	require.NoError(t, err)
	assert.Equal(t, ReservationReserved, res.ReservationStatus)

	// Locked status
	recLocked := recReady
	recLocked.ReservationStatus = ReservationRefunding
	_, err = service.reserveAgreedStake(ctx, recLocked)
	assert.ErrorIs(t, err, ErrStakeLocked)

	// Minimum stake <= 0
	recBadStake := recReady
	recBadStake.Players[0].MaxStakeCoins = 0
	_, err = service.reserveAgreedStake(ctx, recBadStake)
	assert.ErrorIs(t, err, ErrInvalidStake)

	// Insufficient balance
	require.NoError(t, service.Store.Create(ctx, recReady))
	wallet.balances["p1"] = 5 // less than 20
	_, err = service.reserveAgreedStake(ctx, recReady)
	assert.ErrorIs(t, err, ErrInvalidStake)
}

func TestRobotsAndSettlementComprehensive(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)

	// advanceRobots when game closed
	recClosed := GameRecord{ID: "g_bot_closed", Lifecycle: LifecycleCancelled}
	require.NoError(t, service.Store.Create(ctx, recClosed))
	assert.ErrorIs(t, service.advanceRobots(ctx, "g_bot_closed"), ErrGameClosed)

	// advanceRobots between deals with failing deck
	recBetweenDeals := GameRecord{
		ID:        "g_bot_between",
		Started:   true,
		Lifecycle: LifecycleActive,
		Engine:    preferans.Game{Phase: preferans.PhaseBetweenDeals},
	}
	require.NoError(t, service.Store.Create(ctx, recBetweenDeals))
	serviceFailing := New(service.Store, nil, nil, nil)
	serviceFailing.Random = failingIntnSource{err: errInjected}
	assert.Error(t, serviceFailing.advanceRobots(ctx, "g_bot_between"))

	// advanceRobots with invalid current seat
	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)
	game.Current = 99
	recBadSeat := GameRecord{
		ID:        "g_bot_bad_seat",
		Started:   true,
		Lifecycle: LifecycleActive,
		Engine:    game,
		Players:   []Player{{Kind: PlayerRandom}},
	}
	require.NoError(t, service.Store.Create(ctx, recBadSeat))
	assert.Error(t, service.advanceRobots(ctx, "g_bot_bad_seat"))

	// RetrySettlement errors
	// Game not finished -> ErrConcurrentUpdate
	recNotFin := GameRecord{
		ID:         "g_settle_not_fin",
		Engine:     game,
		StakeCoins: 10,
	}
	require.NoError(t, service.Store.Create(ctx, recNotFin))
	assert.ErrorIs(t, service.RetrySettlement(ctx, "g_settle_not_fin"), ErrConcurrentUpdate)

	// StakeCoins <= 0 -> ErrInvalidStake
	gameFin := game
	gameFin.Phase = preferans.PhaseFinished
	recBadStake := GameRecord{
		ID:         "g_settle_bad_stake",
		Engine:     gameFin,
		StakeCoins: 0,
	}
	require.NoError(t, service.Store.Create(ctx, recBadStake))
	assert.ErrorIs(t, service.RetrySettlement(ctx, "g_settle_bad_stake"), ErrInvalidStake)

	// Wallet is nil
	recFin := GameRecord{
		ID:            "g_settle_fin",
		Engine:        gameFin,
		StakeCoins:    10,
		StakeReserved: [3]bool{true, true, true},
		Players: []Player{
			{UserID: "p1", Kind: PlayerHuman},
		},
	}
	require.NoError(t, service.Store.Create(ctx, recFin))
	serviceNilWallet := New(service.Store, nil, nil, nil)
	assert.Error(t, serviceNilWallet.RetrySettlement(ctx, "g_settle_fin"))

	// Missing reserved stake for human player
	recNoStake := recFin
	recNoStake.ID = "g_settle_no_stake"
	recNoStake.StakeReserved = [3]bool{false, false, false}
	require.NoError(t, service.Store.Create(ctx, recNoStake))
	assert.ErrorIs(t, service.RetrySettlement(ctx, "g_settle_no_stake"), ErrInvalidStake)

	_ = wallet
}

func TestTimerComprehensive(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	scheduler := &fakeTimeoutScheduler{}
	service, _, _ := newTestService(nil)
	service.Scheduler = scheduler
	service.Now = func() time.Time { return now }

	// armTurnTimer when !shouldArm and TurnDeadline is set -> clears deadline
	recClear := GameRecord{
		ID:           "g_timer_clear",
		Started:      true,
		Lifecycle:    LifecycleActive,
		MoveTimeout:  0, // disabled
		TurnDeadline: now.Add(time.Minute),
	}
	require.NoError(t, service.Store.Create(ctx, recClear))
	require.NoError(t, service.armTurnTimer(ctx, "g_timer_clear"))
	cleared, err := service.Store.Get(ctx, "g_timer_clear")
	require.NoError(t, err)
	assert.True(t, cleared.TurnDeadline.IsZero())

	// armTurnTimer when scheduler is nil
	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)
	recArmNilSched := GameRecord{
		ID:          "g_arm_nil_sched",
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
	require.NoError(t, service.Store.Create(ctx, recArmNilSched))
	serviceNoSched := New(service.Store, nil, nil, nil)
	serviceNoSched.Now = func() time.Time { return now }
	assert.ErrorIs(t, serviceNoSched.armTurnTimer(ctx, "g_arm_nil_sched"), ErrTimerUnavailable)

	// RunTurnTimeout when TurnDeadline is zero calls ResumeGame
	recZeroDeadline := recArmNilSched
	recZeroDeadline.ID = "g_run_zero_dl"
	recZeroDeadline.TurnNonce = 5
	recZeroDeadline.TurnDeadline = time.Time{}
	require.NoError(t, service.Store.Create(ctx, recZeroDeadline))
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_run_zero_dl", 5))

	// RunTurnTimeout when early (before deadline)
	recEarly := recArmNilSched
	recEarly.ID = "g_run_early"
	recEarly.TurnNonce = 5
	recEarly.TurnDeadline = now.Add(time.Minute)
	require.NoError(t, service.Store.Create(ctx, recEarly))
	assert.NoError(t, service.RunTurnTimeout(ctx, "g_run_early", 5))

	// RunTurnTimeout early with scheduler nil -> ErrTimerUnavailable
	assert.ErrorIs(t, serviceNoSched.RunTurnTimeout(ctx, "g_run_early", 5), ErrTimerUnavailable)

	// reloadSameTimerTurn
	turn := timerTurnIdentityFor(recEarly)
	cancCtx, cancel := context.WithCancel(ctx)
	cancel()
	_, err = service.reloadSameTimerTurn(cancCtx, "g_run_early", turn)
	assert.Error(t, err)

	_, err = service.reloadSameTimerTurn(ctx, "nonexistent", turn)
	assert.ErrorIs(t, err, ErrGameNotFound)

	// Mismatched turn identity
	turnMismatch := turn
	turnMismatch.nonce = 999
	_, err = service.reloadSameTimerTurn(ctx, "g_run_early", turnMismatch)
	assert.Error(t, err)

	// Matching turn
	gotRec, err := service.reloadSameTimerTurn(ctx, "g_run_early", turn)
	require.NoError(t, err)
	assert.Equal(t, "g_run_early", gotRec.ID)

	// awolAction
	recEarly.AWOLStrategy = AWOLWorst
	actWorst, err := service.awolAction(recEarly, recEarly.Engine.Current)
	require.NoError(t, err)
	assert.Equal(t, preferans.ActionPass, actWorst.Type)

	recEarly.AWOLStrategy = AWOLRandom
	actRand, err := service.awolAction(recEarly, recEarly.Engine.Current)
	require.NoError(t, err)
	assert.NotEmpty(t, actRand.ID())

	recEarly.AWOLStrategy = AWOLStrategy("bad")
	_, err = service.awolAction(recEarly, recEarly.Engine.Current)
	assert.ErrorIs(t, err, ErrInvalidTimer)
}

func TestResumeGameComprehensive(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)

	// Store.Get error
	assert.ErrorIs(t, service.ResumeGame(ctx, "nonexistent"), ErrGameNotFound)

	// Default lifecycle (unknown) -> nil
	recUnknown := GameRecord{
		ID:        "g_res_unknown",
		Started:   true,
		Lifecycle: GameLifecycle("unknown"),
	}
	require.NoError(t, service.Store.Create(ctx, recUnknown))
	assert.NoError(t, service.ResumeGame(ctx, "g_res_unknown"))
}

func TestServiceValidationGuards(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)

	// CreateGame guards
	_, err := service.CreateGame(ctx, Player{}, 10)
	assert.Error(t, err) // empty host ID

	_, err = service.CreateGame(ctx, Player{UserID: "h", HandLayout: "bad"}, 10)
	assert.ErrorIs(t, err, ErrInvalidHandLayout)

	serviceNilWallet := New(service.Store, nil, nil, nil)
	_, err = serviceNilWallet.CreateGame(ctx, Player{UserID: "h"}, 10)
	assert.Error(t, err) // nil wallet

	// MintInvite guards
	_, err = serviceNilWallet.MintInvite(ctx, "g", "h")
	assert.Error(t, err) // nil invites

	_, err = service.MintInvite(ctx, "g", "")
	assert.Error(t, err) // empty owner

	// JoinInvite guards
	_, err = serviceNilWallet.JoinInvite(ctx, "inv", "tok", Player{UserID: "p"})
	assert.Error(t, err) // nil invites

	_, err = service.JoinInvite(ctx, "inv", "tok", Player{})
	assert.Error(t, err) // empty user ID

	_, err = service.JoinInvite(ctx, "inv", "tok", Player{UserID: "p", HandLayout: "bad"})
	assert.ErrorIs(t, err, ErrInvalidHandLayout)

	_, err = serviceNilWallet.JoinInvite(ctx, "inv", "1234", Player{UserID: "p"})
	assert.Error(t, err)

	// ResolveInviteShare guards
	_, _, err = serviceNilWallet.ResolveInviteShare(ctx, "inv", "h")
	assert.Error(t, err) // nil invites

	_, _, err = service.ResolveInviteShare(ctx, "", "h")
	assert.Error(t, err)

	// RegisterInviteInlineMessage guards
	_, err = serviceNilWallet.RegisterInviteInlineMessage(ctx, "inv", "h", "msg", "en")
	assert.Error(t, err) // nil invites

	_, err = service.RegisterInviteInlineMessage(ctx, "", "h", "msg", "en")
	assert.ErrorIs(t, err, ErrInviteInvalid)
}

func TestStakesValidationGuards(t *testing.T) {
	ctx := context.Background()
	service, wallet, _ := newTestService(nil)

	// minimumStake
	assert.Equal(t, 0, minimumStake(nil))
	assert.Equal(t, 0, minimumStake([]Player{{MaxStakeCoins: -5}}))
	assert.Equal(t, 10, minimumStake([]Player{{MaxStakeCoins: 10}, {MaxStakeCoins: 20}}))

	// allPlayersReady
	assert.False(t, allPlayersReady(GameRecord{Players: nil}))
	assert.False(t, allPlayersReady(GameRecord{Players: []Player{{Ready: false}}}))
	assert.False(t, allPlayersReady(GameRecord{Players: []Player{{Ready: true, Kind: PlayerHuman, ChatID: 0}}}))

	// SetPlayerStake guards
	serviceNilWallet := New(service.Store, nil, nil, nil)
	_, err := serviceNilWallet.SetPlayerStake(ctx, "g", "u", 10)
	assert.Error(t, err)

	// SetPlayerStake on started game
	wallet.balances["p1"] = 100
	rec := GameRecord{
		ID:        "g_stake_started",
		Started:   true,
		Lifecycle: LifecycleActive,
		Players:   []Player{{UserID: "p1", Kind: PlayerHuman, MaxStakeCoins: 10}},
	}
	require.NoError(t, service.Store.Create(ctx, rec))
	_, err = service.SetPlayerStake(ctx, "g_stake_started", "p1", 20)
	assert.ErrorIs(t, err, ErrGameClosed)

	// SetPlayerStake on closed lobby
	rec.ID = "g_stake_closed"
	rec.Started = false
	rec.Lifecycle = LifecycleCancelled
	require.NoError(t, service.Store.Create(ctx, rec))
	_, err = service.SetPlayerStake(ctx, "g_stake_closed", "p1", 20)
	assert.ErrorIs(t, err, ErrGameClosed)

	// SetPlayerStake with negative stake
	rec.ID = "g_stake_open"
	rec.Lifecycle = LifecycleLobby
	require.NoError(t, service.Store.Create(ctx, rec))
	_, err = service.SetPlayerStake(ctx, "g_stake_open", "p1", -1)
	assert.ErrorIs(t, err, ErrInvalidStake)
}

func TestLifecycleExtraGuards(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC)
	service, _, _ := newTestService(nil)
	service.Now = func() time.Time { return now }

	// scheduleCurrentActiveGameExpiry on nonexistent
	assert.ErrorIs(t, service.scheduleCurrentActiveGameExpiry(ctx, "nonexistent"), ErrGameNotFound)

	// RunLobbyExpiry on mismatched expiry
	recLobby := GameRecord{
		ID:             "g_lob_mismatch",
		Lifecycle:      LifecycleLobby,
		LobbyExpiresAt: now.Add(time.Hour),
	}
	require.NoError(t, service.Store.Create(ctx, recLobby))
	assert.NoError(t, service.RunLobbyExpiry(ctx, "g_lob_mismatch", now.Add(2*time.Hour)))

	// RunActiveGameExpiry on mismatched expiry
	recAct := GameRecord{
		ID:                "g_act_mismatch",
		Started:           true,
		Lifecycle:         LifecycleActive,
		ActiveExpiryNonce: 1,
		ActiveExpiresAt:   now.Add(time.Hour),
	}
	require.NoError(t, service.Store.Create(ctx, recAct))
	assert.NoError(t, service.RunActiveGameExpiry(ctx, "g_act_mismatch", 1, now.Add(2*time.Hour)))

	// closeLobby when lifecycle != LifecycleLobby (e.g. Finished) returns ErrGameClosed
	recFin := GameRecord{
		ID:        "g_close_fin",
		Lifecycle: LifecycleFinished,
	}
	require.NoError(t, service.Store.Create(ctx, recFin))
	_, err := service.closeLobby(ctx, "g_close_fin", "", LifecycleCancelled, CloseReasonHostCancelled)
	assert.ErrorIs(t, err, ErrGameClosed)

	// RetryRefund with StakeCoins <= 0 marks refunded
	recRefBadStake := GameRecord{
		ID:                "g_ref_bad_stake",
		Lifecycle:         LifecycleCancelled,
		ReservationStatus: ReservationRefunding,
		StakeCoins:        0,
		StakeReserved:     [3]bool{true, false, false},
	}
	require.NoError(t, service.Store.Create(ctx, recRefBadStake))
	require.NoError(t, service.RetryRefund(ctx, "g_ref_bad_stake"))

	// RetryRefund with nil wallet
	recRefOk := GameRecord{
		ID:                "g_ref_nil_w",
		Lifecycle:         LifecycleCancelled,
		ReservationStatus: ReservationRefunding,
		StakeCoins:        10,
	}
	require.NoError(t, service.Store.Create(ctx, recRefOk))
	serviceNilWallet := New(service.Store, nil, nil, nil)
	assert.Error(t, serviceNilWallet.RetryRefund(ctx, "g_ref_nil_w"))
}

func TestViewGapsAndPrompt(t *testing.T) {
	// previousLowerBid returns false when highest bid is rank 0 and no other bids
	var auction preferans.Auction
	auction.Highest = preferans.GameContract(6, preferans.Spades) // rank 0
	auction.History = []preferans.AuctionCall{
		{Seat: 0, Action: preferans.Action{Type: preferans.ActionBid, Contract: preferans.GameContract(6, preferans.Spades)}},
	}
	_, _, ok := previousLowerBid(auction)
	assert.False(t, ok)

	// aiPrompt with non-bid action in auction history (hits line 400 continue)
	deck := preferans.Deck()
	game, err := preferans.NewGame(deck, 10, 10)
	require.NoError(t, err)
	game.Auction.History = []preferans.AuctionCall{
		{Seat: 0, Action: preferans.Action{Type: preferans.ActionWhist}}, // not a public auction action
	}
	rec := GameRecord{
		ID:        "g_prompt_whist",
		Started:   true,
		Lifecycle: LifecycleActive,
		Players: []Player{
			{UserID: "p1", Name: "Alice", Kind: PlayerAI},
			{UserID: "p2", Name: "Bob", Kind: PlayerHuman},
			{UserID: "p3", Name: "Carol", Kind: PlayerHuman},
		},
		Engine: game,
	}
	prompt := aiPrompt(rec, 0, nil)
	assert.NotEmpty(t, prompt)
}
