// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

func TestRobotNamesAreStableAndDistinct(t *testing.T) {
	t.Run("random", func(t *testing.T) {
		ctx := context.Background()
		service, _, _ := newTestService(nil)
		lobby, err := service.CreateGame(ctx, Player{UserID: "host", Name: "Host"}, 10)
		if err != nil {
			t.Fatal(err)
		}

		view, err := service.AddRobot(ctx, lobby.GameID, "host", PlayerRandom, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := view.Players[1].Name; got != "Randomer" {
			t.Fatalf("first random name = %q, want Randomer", got)
		}

		view, err = service.AddRobot(ctx, lobby.GameID, "host", PlayerRandom, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := []string{view.Players[1].Name, view.Players[2].Name}; got[0] != "Randomer" || got[1] != "Randomus" {
			t.Fatalf("random names = %v, want [Randomer Randomus]", got)
		}

		stored, err := service.Store.Get(ctx, lobby.GameID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.Players[1].Name != "Randomer" || stored.Players[2].Name != "Randomus" {
			t.Fatalf("persisted random names = %q, %q",
				stored.Players[1].Name, stored.Players[2].Name)
		}
	})

	t.Run("duplicate AI model", func(t *testing.T) {
		ctx := context.Background()
		service, _, _ := newTestService(&scriptedAI{})
		lobby, err := service.CreateGame(ctx, Player{UserID: "host", Name: "Host"}, 10)
		if err != nil {
			t.Fatal(err)
		}

		view, err := service.AddRobot(ctx, lobby.GameID, "host", PlayerAI, ModelHaiku)
		if err != nil {
			t.Fatal(err)
		}
		if got := view.Players[1].Name; got != "Haiku" {
			t.Fatalf("single Haiku name = %q, want Haiku", got)
		}

		view, err = service.AddRobot(ctx, lobby.GameID, "host", PlayerAI, ModelHaiku)
		if err != nil {
			t.Fatal(err)
		}
		if got := []string{view.Players[1].Name, view.Players[2].Name}; got[0] != "Haiku 1" || got[1] != "Haiku 2" {
			t.Fatalf("duplicate Haiku names = %v, want [Haiku 1 Haiku 2]", got)
		}

		view, err = service.RemoveLastRobot(ctx, lobby.GameID, "host")
		if err != nil {
			t.Fatal(err)
		}
		if got := view.Players[1].Name; got != "Haiku" {
			t.Fatalf("remaining Haiku name = %q, want Haiku", got)
		}
	})
}

func TestHandLayoutDefaultsPersistsAndRemainsViewerPrivate(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	lobby, err := service.CreateGame(ctx, Player{UserID: "host", Name: "Host"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if lobby.HandLayout != HandLayoutBySuit {
		t.Fatalf("host default layout = %q, want %q", lobby.HandLayout, HandLayoutBySuit)
	}

	invite, err := service.MintInvite(ctx, lobby.GameID, "host")
	if err != nil {
		t.Fatal(err)
	}
	friendView, err := service.JoinInvite(ctx, invite.ID, invite.Token, Player{
		UserID: "friend",
		Name:   "Friend",
	})
	if err != nil {
		t.Fatal(err)
	}
	if friendView.HandLayout != HandLayoutBySuit {
		t.Fatalf("friend default layout = %q, want %q", friendView.HandLayout, HandLayoutBySuit)
	}

	friendView, err = service.SetHandLayout(ctx, lobby.GameID, "friend", HandLayoutTable)
	if err != nil {
		t.Fatal(err)
	}
	if friendView.HandLayout != HandLayoutTable {
		t.Fatalf("friend layout = %q, want %q", friendView.HandLayout, HandLayoutTable)
	}

	hostView, err := service.GetView(ctx, lobby.GameID, "host")
	if err != nil {
		t.Fatal(err)
	}
	if hostView.HandLayout != HandLayoutBySuit {
		t.Fatalf("host layout changed with friend: %q", hostView.HandLayout)
	}

	stored, err := service.Store.Get(ctx, lobby.GameID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Players[0].HandLayout != HandLayoutBySuit ||
		stored.Players[1].HandLayout != HandLayoutTable {
		t.Fatalf("persisted layouts = %q, %q",
			stored.Players[0].HandLayout, stored.Players[1].HandLayout)
	}

	if _, err = service.SetHandLayout(
		ctx, lobby.GameID, "friend", HandLayout("columns"),
	); !errors.Is(err, ErrInvalidHandLayout) {
		t.Fatalf("invalid layout error = %v, want %v", err, ErrInvalidHandLayout)
	}
}

func TestLegacyEmptyHandLayoutUsesUXDefault(t *testing.T) {
	record := GameRecord{
		ID:            "legacy",
		HostUserID:    "host",
		PointsPerCoin: 10,
		Players: []Player{{
			UserID:        "host",
			Name:          "Host",
			Kind:          PlayerHuman,
			MaxStakeCoins: 50,
		}},
	}
	view, err := viewFor(record, "host")
	if err != nil {
		t.Fatal(err)
	}
	if view.HandLayout != HandLayoutBySuit {
		t.Fatalf("legacy effective layout = %q, want %q", view.HandLayout, HandLayoutBySuit)
	}
}

func TestPlayerLocaleIsNormalizedPersistedAndViewerSpecific(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	hostView, err := service.CreateGame(ctx, Player{
		UserID: "host",
		Name:   "Host",
		Locale: "RU-ru",
	}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if hostView.Locale != LocaleRussian {
		t.Fatalf("host locale = %q, want %q", hostView.Locale, LocaleRussian)
	}

	invite, err := service.MintInvite(ctx, hostView.GameID, "host")
	if err != nil {
		t.Fatal(err)
	}
	friendView, err := service.JoinInvite(ctx, invite.ID, invite.Token, Player{
		UserID: "friend",
		Name:   "Friend",
		Locale: "en-GB",
	})
	if err != nil {
		t.Fatal(err)
	}
	if friendView.Locale != LocaleEnglish {
		t.Fatalf("friend locale = %q, want %q", friendView.Locale, LocaleEnglish)
	}

	hostView, err = service.GetView(ctx, hostView.GameID, "host")
	if err != nil {
		t.Fatal(err)
	}
	if hostView.Locale != LocaleRussian {
		t.Fatalf("host locale changed after English player joined: %q", hostView.Locale)
	}

	stored, err := service.Store.Get(ctx, hostView.GameID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Players[0].Locale != LocaleRussian ||
		stored.Players[1].Locale != LocaleEnglish {
		t.Fatalf("persisted locales = %q, %q",
			stored.Players[0].Locale, stored.Players[1].Locale)
	}

	fallbackView, err := service.CreateGame(ctx, Player{
		UserID: "fallback",
		Name:   "Fallback",
		Locale: "uk-UA",
	}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if fallbackView.Locale != LocaleEnglish {
		t.Fatalf("unsupported locale fallback = %q, want %q",
			fallbackView.Locale, LocaleEnglish)
	}
}

func TestSetPlayerMessageRefreshesLocaleWithoutClobberingOnBlank(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	view, err := service.CreateGame(ctx, Player{
		UserID: "host",
		Name:   "Host",
		Locale: "ru-RU",
	}, 10)
	if err != nil {
		t.Fatal(err)
	}

	view, err = service.SetPlayerMessage(ctx, view.GameID, "host", 100, 200, "")
	if err != nil {
		t.Fatal(err)
	}
	if view.Locale != LocaleRussian {
		t.Fatalf("blank bind clobbered Russian locale: %q", view.Locale)
	}

	view, err = service.SetPlayerMessage(ctx, view.GameID, "host", 100, 201, "en-US")
	if err != nil {
		t.Fatal(err)
	}
	if view.Locale != LocaleEnglish {
		t.Fatalf("English bind locale = %q, want %q", view.Locale, LocaleEnglish)
	}

	view, err = service.SetPlayerMessage(ctx, view.GameID, "host", 100, 202, "RU")
	if err != nil {
		t.Fatal(err)
	}
	if view.Locale != LocaleRussian {
		t.Fatalf("Russian rebind locale = %q, want %q", view.Locale, LocaleRussian)
	}

	stored, err := service.Store.Get(ctx, view.GameID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Players[0].Locale != LocaleRussian ||
		stored.Players[0].ChatID != 100 ||
		stored.Players[0].MessageID != 202 {
		t.Fatalf("bound player = %+v", stored.Players[0])
	}
}

func TestLegacyEmptyLocaleDefaultsToEnglishAndInitializesOnBind(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	record := GameRecord{
		ID:            "legacy-locale",
		HostUserID:    "host",
		PointsPerCoin: 10,
		Players: []Player{{
			UserID:        "host",
			Name:          "Host",
			Kind:          PlayerHuman,
			MaxStakeCoins: 50,
		}},
	}
	if err := service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}

	view, err := service.GetView(ctx, record.ID, "host")
	if err != nil {
		t.Fatal(err)
	}
	if view.Locale != LocaleEnglish {
		t.Fatalf("legacy effective locale = %q, want %q", view.Locale, LocaleEnglish)
	}

	if _, err = service.SetPlayerMessage(ctx, record.ID, "host", 1, 2, ""); err != nil {
		t.Fatal(err)
	}
	stored, err := service.Store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Players[0].Locale != LocaleEnglish {
		t.Fatalf("legacy stored locale = %q, want %q",
			stored.Players[0].Locale, LocaleEnglish)
	}
}

func TestGameRecordRejectsNonCanonicalLocale(t *testing.T) {
	record := GameRecord{
		ID:            "invalid-locale",
		HostUserID:    "host",
		PointsPerCoin: 10,
		Players: []Player{{
			UserID:        "host",
			Name:          "Host",
			Kind:          PlayerHuman,
			HandLayout:    DefaultHandLayout,
			Locale:        "ru-RU",
			MaxStakeCoins: 50,
		}},
	}
	if err := record.Validate(); !errors.Is(err, ErrInvalidLocale) {
		t.Fatalf("validation error = %v, want %v", err, ErrInvalidLocale)
	}
}

func TestSetHandLayoutDuringActiveTurnDoesNotResetTimerOrEngine(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	record := activeMetadataRecord()
	record.MoveTimeout = 30
	record.TurnNonce = 42
	record.TurnDeadline = time.Date(2026, 7, 26, 12, 0, 30, 0, time.UTC)
	record.Engine.Phase = preferans.PhasePlaying
	record.Engine.Contract = preferans.GameContract(6, preferans.Spades)
	record.Engine.Hands[0] = []preferans.Card{{Suit: preferans.Spades, Rank: preferans.Ace}}
	if err := service.Store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}

	view, err := service.SetHandLayout(ctx, record.ID, "alice", HandLayoutTable)
	if err != nil {
		t.Fatal(err)
	}
	if view.HandLayout != HandLayoutTable {
		t.Fatalf("view layout = %q, want %q", view.HandLayout, HandLayoutTable)
	}

	stored, err := service.Store.Get(ctx, record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.TurnNonce != 42 || !stored.TurnDeadline.Equal(record.TurnDeadline) {
		t.Fatalf("timer changed: nonce=%d deadline=%s",
			stored.TurnNonce, stored.TurnDeadline)
	}
	if stored.Engine.Phase != preferans.PhasePlaying ||
		stored.Engine.Contract != record.Engine.Contract ||
		len(stored.Engine.Hands[0]) != 1 ||
		stored.Engine.Hands[0][0] != record.Engine.Hands[0][0] {
		t.Fatalf("engine changed while setting hand layout: %+v", stored.Engine)
	}
}

func TestViewIncludesAuctionPeopleAndPriorStrictlyLowerBid(t *testing.T) {
	sixSpades := preferans.GameContract(6, preferans.Spades)
	sixClubs := preferans.GameContract(6, preferans.Clubs)
	sixDiamonds := preferans.GameContract(6, preferans.Diamonds)
	record := activeMetadataRecord()
	record.Engine.Phase = preferans.PhaseBidding
	record.Engine.Auction = preferans.Auction{
		Highest:       sixDiamonds,
		HighestBidder: 0,
		History: []preferans.AuctionCall{
			{Seat: 0, Action: preferans.Action{Type: preferans.ActionBid, Contract: sixSpades}},
			{Seat: 1, Action: preferans.Action{Type: preferans.ActionBid, Contract: sixClubs}},
			{Seat: 2, Action: preferans.Action{Type: preferans.ActionPass}},
			{Seat: 1, Action: preferans.Action{Type: preferans.ActionBid, Contract: sixDiamonds}},
			// The forehand holds the same bid. This equal call must not be
			// presented as the previous lower bid.
			{Seat: 0, Action: preferans.Action{Type: preferans.ActionBid, Contract: sixDiamonds}},
		},
	}

	view, err := viewFor(record, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if view.HighestBid != sixDiamonds.Label() || view.HighestBidder != "Alice" {
		t.Fatalf("highest bid = %q by %q", view.HighestBid, view.HighestBidder)
	}
	if view.PreviousBid != sixClubs.Label() || view.PreviousBidder != "Bob" {
		t.Fatalf("previous lower bid = %q by %q, want %q by Bob",
			view.PreviousBid, view.PreviousBidder, sixClubs.Label())
	}
}

func TestViewIncludesTalonOwnerOnlyWhenApplicable(t *testing.T) {
	record := activeMetadataRecord()
	record.Engine.Phase = preferans.PhaseDiscarding
	record.Engine.Declarer = 1
	record.Engine.Talon = []preferans.Card{
		{Suit: preferans.Spades, Rank: preferans.Ace},
		{Suit: preferans.Hearts, Rank: preferans.Seven},
	}

	view, err := viewFor(record, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Talon) != 2 || view.TalonOwner != "Bob" {
		t.Fatalf("talon = %v, owner = %q, want Bob", view.Talon, view.TalonOwner)
	}

	record.Engine.Phase = preferans.PhasePlaying
	record.Engine.Contract = preferans.AllPass
	record.Engine.Declarer = -1
	record.Engine.TrickNumber = 0
	view, err = viewFor(record, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Talon) != 1 || view.TalonOwner != "" {
		t.Fatalf("all-pass talon = %v, owner = %q, want no owner",
			view.Talon, view.TalonOwner)
	}
}

func TestResolveInviteShareIsFreshAndRestrictedToHost(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	lobby, err := service.CreateGame(ctx, Player{UserID: "host", Name: "Host"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := service.MintInvite(ctx, lobby.GameID, "host")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.SetPointsPerCoin(ctx, lobby.GameID, "host", 25); err != nil {
		t.Fatal(err)
	}

	share, preview, err := service.ResolveInviteShare(ctx, invite.ID, "host")
	if err != nil {
		t.Fatal(err)
	}
	if share.Invite != invite || share.GameID != lobby.GameID {
		t.Fatalf("invite share = %+v", share)
	}
	if preview.PointsPerCoin != 25 || len(preview.Players) != 1 {
		t.Fatalf("invite preview is stale: %+v", preview)
	}

	if _, _, err = service.ResolveInviteShare(ctx, invite.ID, "stranger"); err == nil {
		t.Fatal("stranger resolved owner-only invite share")
	}

	for i := 0; i < 2; i++ {
		if _, err = service.AddRobot(ctx, lobby.GameID, "host", PlayerRandom, ""); err != nil {
			t.Fatalf("add robot %d: %v", i+1, err)
		}
	}
	if _, _, err = service.ResolveInviteShare(ctx, invite.ID, "host"); !errors.Is(err, ErrLobbyFull) {
		t.Fatalf("full lobby share error = %v, want %v", err, ErrLobbyFull)
	}
}

func TestResolveInviteSharePropagatesStableInviteErrors(t *testing.T) {
	ctx := context.Background()
	service, _, invites := newTestService(nil)
	lobby, err := service.CreateGame(ctx, Player{UserID: "host", Name: "Host"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.MintInvite(ctx, lobby.GameID, "host"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []error{
		ErrInviteNotFound,
		ErrInviteInvalid,
		ErrInviteExpired,
		ErrInviteFull,
		ErrInviteInactive,
		ErrInviteNotOwner,
	} {
		invites.shareErr = want
		if _, _, err = service.ResolveInviteShare(ctx, "invite1", "host"); !errors.Is(err, want) {
			t.Errorf("ResolveInviteShare() = %v, want errors.Is(_, %v)", err, want)
		}
	}
}

func TestRegisterInviteInlineMessagePersistsOpaqueTargetWithoutChatID(t *testing.T) {
	ctx := context.Background()
	service, _, _ := newTestService(nil)
	lobby, err := service.CreateGame(ctx, Player{
		UserID: "host", Name: "Alice", Kind: PlayerHuman,
	}, 10)
	if err != nil {
		t.Fatal(err)
	}
	invite, err := service.MintInvite(ctx, lobby.GameID, "host")
	if err != nil {
		t.Fatal(err)
	}

	view, err := service.RegisterInviteInlineMessage(
		ctx, invite.ID, "host", "opaque-inline-message-1", "en-US",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.InlineInvites) != 1 ||
		view.InlineInvites[0].InviteID != invite.ID ||
		view.InlineInvites[0].InlineMessageID != "opaque-inline-message-1" ||
		view.InlineInvites[0].Locale != LocaleEnglish {
		t.Fatalf("inline invite association = %#v", view.InlineInvites)
	}

	// Repeated chosen-result delivery is idempotent and may refresh locale.
	view, err = service.RegisterInviteInlineMessage(
		ctx, invite.ID, "host", "opaque-inline-message-1", "ru-RU",
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.InlineInvites) != 1 || view.InlineInvites[0].Locale != LocaleRussian {
		t.Fatalf("idempotent inline invite association = %#v", view.InlineInvites)
	}

	record, err := service.Store.Get(ctx, lobby.GameID)
	if err != nil {
		t.Fatal(err)
	}
	if len(record.InlineInvites) != 1 ||
		record.InlineInvites[0].InlineMessageID != "opaque-inline-message-1" {
		t.Fatalf("durable inline invite association = %#v", record.InlineInvites)
	}
	if _, err = service.RegisterInviteInlineMessage(
		ctx, invite.ID, "stranger", "opaque-inline-message-2", "en",
	); err == nil {
		t.Fatal("non-owner registered an inline invitation")
	}
}

func activeMetadataRecord() GameRecord {
	return GameRecord{
		ID:            "metadata",
		HostUserID:    "alice",
		Started:       true,
		Lifecycle:     LifecycleActive,
		PointsPerCoin: 10,
		Players: []Player{
			{UserID: "alice", Name: "Alice", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "bob", Name: "Bob", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "carol", Name: "Carol", Kind: PlayerHuman, MaxStakeCoins: 50},
		},
		Engine: preferans.Game{
			Deal:        1,
			PoolTarget:  10,
			Current:     0,
			CurrentHand: 0,
			Declarer:    -1,
		},
	}
}
