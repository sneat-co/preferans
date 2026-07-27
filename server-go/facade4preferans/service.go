// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

type Service struct {
	Store            Store
	Wallet           CoinWallet
	Invites          InvitePort
	AI               AIClient
	AIAttemptTimeout time.Duration
	Scheduler        TimeoutScheduler
	LobbyScheduler   LobbyExpiryScheduler
	ActiveScheduler  ActiveGameExpiryScheduler
	Random           IntnSource
	Now              func() time.Time
	PoolTarget       int
	MaxDeals         int
}

const DefaultMaxStakeCoins = 50
const RobotMaxStakeCoins = 100
const DefaultPoolTarget = 10
const DefaultMaxDeals = 100

func New(store Store, wallet CoinWallet, invites InvitePort, ai AIClient) *Service {
	return &Service{
		Store: store, Wallet: wallet, Invites: invites, AI: ai,
		AIAttemptTimeout: DefaultAIAttemptTimeout,
		Random:           cryptoSource{},
		Now:              time.Now,
		PoolTarget:       DefaultPoolTarget,
		MaxDeals:         DefaultMaxDeals,
	}
}

func (s *Service) CreateGame(ctx context.Context, host Player, pointsPerCoin int) (View, error) {
	if host.UserID == "" {
		return View{}, errors.New("host user ID is required")
	}
	if pointsPerCoin <= 0 {
		return View{}, ErrInvalidRate
	}
	if !host.HandLayout.Valid() {
		return View{}, ErrInvalidHandLayout
	}
	if s.Wallet == nil {
		return View{}, errors.New("preferans: coin wallet is not configured")
	}
	host.Kind = PlayerHuman
	host.HandLayout = effectiveHandLayout(host.HandLayout)
	host.Locale = normalizeLocale(host.Locale)
	host.MaxStakeCoins = DefaultMaxStakeCoins
	host.Ready = false
	if err := s.Wallet.EnsureDailyAllowance(ctx, host.UserID); err != nil {
		return View{}, fmt.Errorf("grant game coins: %w", err)
	}
	now := s.Now().UTC()
	record := GameRecord{
		ID: newGameID(), HostUserID: host.UserID, Players: []Player{host},
		PointsPerCoin:     pointsPerCoin,
		Lifecycle:         LifecycleLobby,
		ReservationStatus: ReservationOpen,
		SettlementStatus:  SettlementNone,
		LobbyExpiresAt:    now.Add(DefaultLobbyLifetime),
		CreatedAt:         now, UpdatedAt: now,
	}
	if err := record.Validate(); err != nil {
		return View{}, err
	}
	if err := s.Store.Create(ctx, record); err != nil {
		return View{}, err
	}
	if err := s.scheduleLobbyExpiry(ctx, record); err != nil {
		// The lobby itself remains valid. Return the durable warning on the
		// first card rather than requiring an extra refresh to reveal it.
		if latest, getErr := s.Store.Get(ctx, record.ID); getErr == nil {
			record = latest
		}
	}
	return viewFor(record, host.UserID)
}

func (s *Service) AddRobot(ctx context.Context, gameID, hostUserID string, kind PlayerKind, model AIModel) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	if kind == PlayerAI && s.AI == nil {
		return View{}, ErrAIUnavailable
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if err := requireMutableLobbyHost(game, hostUserID); err != nil {
			return err
		}
		if len(game.Players) >= preferans.PlayerCount {
			return ErrLobbyFull
		}
		number := len(game.Players)
		player := Player{
			Kind:          kind,
			HandLayout:    DefaultHandLayout,
			MaxStakeCoins: RobotMaxStakeCoins,
			Ready:         true,
		}
		switch kind {
		case PlayerRandom:
			player.UserID = fmt.Sprintf("robot:random:%d", number)
		case PlayerAI:
			if model != ModelHaiku && model != ModelSonnet && model != ModelOpus {
				return fmt.Errorf("unknown AI model %q", model)
			}
			player.UserID = fmt.Sprintf("robot:%s:%d", model, number)
			player.AIModel = model
		default:
			return fmt.Errorf("unsupported robot kind %q", kind)
		}
		game.Players = append(game.Players, player)
		normalizeRobotNames(game.Players)
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, hostUserID)
}

func (s *Service) RemoveLastRobot(ctx context.Context, gameID, hostUserID string) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if err := requireMutableLobbyHost(game, hostUserID); err != nil {
			return err
		}
		if len(game.Players) <= 1 || game.Players[len(game.Players)-1].IsHuman() {
			return ErrPlayerNotFound
		}
		game.Players = game.Players[:len(game.Players)-1]
		normalizeRobotNames(game.Players)
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, hostUserID)
}

func (s *Service) SetPointsPerCoin(ctx context.Context, gameID, hostUserID string, pointsPerCoin int) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	if pointsPerCoin <= 0 {
		return View{}, ErrInvalidRate
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if err := requireMutableLobbyHost(game, hostUserID); err != nil {
			return err
		}
		game.PointsPerCoin = pointsPerCoin
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, hostUserID)
}

func (s *Service) SetTimer(
	ctx context.Context,
	gameID, hostUserID string,
	moveTimeoutSeconds int,
	strategy AWOLStrategy,
) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	if moveTimeoutSeconds != 0 && (moveTimeoutSeconds < 15 || moveTimeoutSeconds > 600) {
		return View{}, ErrInvalidTimer
	}
	if strategy == "" {
		strategy = AWOLRandom
	}
	if strategy != AWOLRandom && strategy != AWOLWorst {
		return View{}, ErrInvalidTimer
	}
	if moveTimeoutSeconds > 0 && s.Scheduler == nil {
		return View{}, ErrTimerUnavailable
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if err := requireMutableLobbyHost(game, hostUserID); err != nil {
			return err
		}
		game.MoveTimeout = moveTimeoutSeconds
		game.AWOLStrategy = strategy
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, hostUserID)
}

func (s *Service) MintInvite(ctx context.Context, gameID, hostUserID string) (Invite, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return Invite{}, err
	}
	if s.Invites == nil {
		return Invite{}, errors.New("preferans: invitus is not configured")
	}
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return Invite{}, err
	}
	if err := requireLobbyHost(&game, hostUserID); err != nil {
		return Invite{}, err
	}
	if len(game.Players) >= preferans.PlayerCount {
		return Invite{}, ErrLobbyFull
	}
	invite, err := s.Invites.Mint(ctx, gameID, hostUserID)
	if err != nil {
		return Invite{}, err
	}
	_, err = s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if game.Started {
			return ErrNotInLobby
		}
		if effectiveLifecycle(*game) != LifecycleLobby {
			return ErrGameClosed
		}
		if effectiveReservationStatus(*game) != ReservationOpen {
			return ErrStakeLocked
		}
		if len(game.Players) >= preferans.PlayerCount {
			return ErrLobbyFull
		}
		game.InviteID = invite.ID
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	return invite, err
}

func (s *Service) JoinInvite(ctx context.Context, inviteID, token string, player Player) (View, error) {
	if s.Invites == nil {
		return View{}, errors.New("preferans: invitus is not configured")
	}
	if !player.HandLayout.Valid() {
		return View{}, ErrInvalidHandLayout
	}
	gameID, err := s.Invites.Resolve(ctx, inviteID, token)
	if err != nil {
		return View{}, err
	}
	if err = s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	if err = s.Wallet.EnsureDailyAllowance(ctx, player.UserID); err != nil {
		return View{}, fmt.Errorf("grant game coins: %w", err)
	}
	player.Kind = PlayerHuman
	player.HandLayout = effectiveHandLayout(player.HandLayout)
	player.Locale = normalizeLocale(player.Locale)
	player.MaxStakeCoins = DefaultMaxStakeCoins
	player.Ready = false
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if game.Started {
			return ErrNotInLobby
		}
		if effectiveLifecycle(*game) != LifecycleLobby {
			return ErrGameClosed
		}
		if len(game.Players) >= preferans.PlayerCount {
			return ErrLobbyFull
		}
		if playerSeat(game.Players, player.UserID) >= 0 {
			return ErrAlreadyJoined
		}
		game.Players = append(game.Players, player)
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	if err = s.Invites.Accept(ctx, inviteID, token, player.UserID); err != nil {
		_, _ = s.Store.Update(ctx, gameID, func(game *GameRecord) error {
			seat := playerSeat(game.Players, player.UserID)
			if seat > 0 && !game.Started {
				game.Players = append(game.Players[:seat], game.Players[seat+1:]...)
			}
			return nil
		})
		return View{}, err
	}
	return viewFor(record, player.UserID)
}

// ResolveInviteShare returns fresh table data and the private deep-link
// credential only to the current lobby host. Inline-query text stays opaque:
// it carries the invite ID, while this server-side resolution supplies token.
func (s *Service) ResolveInviteShare(
	ctx context.Context,
	inviteID, ownerUserID string,
) (InviteShare, View, error) {
	if s.Invites == nil {
		return InviteShare{}, View{}, errors.New("preferans: invitus is not configured")
	}
	share, err := s.Invites.ResolveForOwner(ctx, inviteID, ownerUserID)
	if err != nil {
		return InviteShare{}, View{}, err
	}
	// Keep the business association separate from the public inline query:
	// adapter validation gives us a Preferans game ID, while the game record
	// proves the querying Telegram user is still the lobby host.
	if err = s.expireLobbyIfDue(ctx, share.GameID); err != nil {
		return InviteShare{}, View{}, err
	}
	game, err := s.Store.Get(ctx, share.GameID)
	if err != nil {
		return InviteShare{}, View{}, err
	}
	if err = requireLobbyHost(&game, ownerUserID); err != nil {
		return InviteShare{}, View{}, err
	}
	if len(game.Players) >= preferans.PlayerCount {
		return InviteShare{}, View{}, ErrLobbyFull
	}
	view, err := viewFor(game, ownerUserID)
	if err != nil {
		return InviteShare{}, View{}, err
	}
	return share, view, nil
}

// RegisterInviteInlineMessage durably associates Telegram's opaque
// inline_message_id with the underlying invite/game. ChosenInlineResult has no
// destination chat ID, and none is needed to edit an inline message later.
func (s *Service) RegisterInviteInlineMessage(
	ctx context.Context,
	inviteID, ownerUserID, inlineMessageID, locale string,
) (View, error) {
	if s.Invites == nil {
		return View{}, errors.New("preferans: invitus is not configured")
	}
	if inviteID == "" || ownerUserID == "" || inlineMessageID == "" {
		return View{}, ErrInviteInvalid
	}
	share, err := s.Invites.ResolveForOwner(ctx, inviteID, ownerUserID)
	if err != nil {
		return View{}, err
	}
	record, err := s.Store.Update(ctx, share.GameID, func(game *GameRecord) error {
		if game.HostUserID != ownerUserID {
			return ErrInviteNotOwner
		}
		inlineInvite := InlineInvite{
			InviteID:        inviteID,
			InlineMessageID: inlineMessageID,
			Locale:          normalizeLocale(locale),
		}
		for i := range game.InlineInvites {
			if game.InlineInvites[i].InlineMessageID == inlineMessageID {
				game.InlineInvites[i] = inlineInvite
				game.UpdatedAt = s.Now().UTC()
				return nil
			}
		}
		if len(game.InlineInvites) >= maxInlineInvitesPerGame {
			copy(game.InlineInvites, game.InlineInvites[1:])
			game.InlineInvites[len(game.InlineInvites)-1] = inlineInvite
		} else {
			game.InlineInvites = append(game.InlineInvites, inlineInvite)
		}
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, ownerUserID)
}

func (s *Service) SetPlayerMessage(
	ctx context.Context,
	gameID, userID string,
	chatID int64,
	messageID int,
	locale string,
) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if effectiveLifecycle(*game) == LifecycleCancelled || effectiveLifecycle(*game) == LifecycleExpired {
			return ErrGameClosed
		}
		seat := playerSeat(game.Players, userID)
		if seat < 0 {
			return ErrPlayerNotFound
		}
		game.Players[seat].ChatID = chatID
		game.Players[seat].MessageID = messageID
		switch {
		case strings.TrimSpace(locale) != "":
			game.Players[seat].Locale = normalizeLocale(locale)
		case game.Players[seat].Locale == "":
			game.Players[seat].Locale = LocaleEnglish
		case !validLocale(game.Players[seat].Locale):
			game.Players[seat].Locale = normalizeLocale(game.Players[seat].Locale)
		}
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, userID)
}

// SetHandLayout updates only the requesting player's presentation preference.
// It remains available after the lobby starts and does not mutate engine state
// or reset a running move timer.
func (s *Service) SetHandLayout(
	ctx context.Context,
	gameID, userID string,
	layout HandLayout,
) (View, error) {
	if !layout.Valid() || layout == "" {
		return View{}, ErrInvalidHandLayout
	}
	record, err := s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		seat := playerSeat(game.Players, userID)
		if seat < 0 || !game.Players[seat].IsHuman() {
			return ErrPlayerNotFound
		}
		game.Players[seat].HandLayout = layout
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	return viewFor(record, userID)
}

func (s *Service) StartGame(ctx context.Context, gameID, hostUserID string) (View, error) {
	if err := s.expireLobbyIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return View{}, err
	}
	if game.HostUserID != hostUserID {
		return View{}, ErrNotHost
	}
	if game.Started {
		if err = s.scheduleActiveGameExpiry(ctx, game); err != nil {
			return View{}, err
		}
		return s.GetView(ctx, gameID, hostUserID)
	}
	if effectiveLifecycle(game) != LifecycleLobby {
		return View{}, ErrGameClosed
	}
	if len(game.Players) != preferans.PlayerCount {
		return View{}, ErrNeedThreePlayers
	}
	if !playersReadyAndReserved(game) {
		return View{}, ErrPlayerNotReady
	}
	if err = s.startReservedGame(ctx, gameID); err != nil {
		return View{}, err
	}
	return s.GetView(ctx, gameID, hostUserID)
}

func (s *Service) startReservedGame(ctx context.Context, gameID string) error {
	game, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return err
	}
	if game.Started {
		return nil
	}
	if effectiveLifecycle(game) != LifecycleLobby {
		return ErrGameClosed
	}
	if len(game.Players) != preferans.PlayerCount {
		return ErrNeedThreePlayers
	}
	if !playersReadyAndReserved(game) {
		return ErrPlayerNotReady
	}
	deck, err := preferans.ShuffledDeck(s.Random)
	if err != nil {
		return err
	}
	poolTarget := s.PoolTarget
	if poolTarget <= 0 {
		poolTarget = DefaultPoolTarget
	}
	maxDeals := s.MaxDeals
	if maxDeals <= 0 {
		maxDeals = DefaultMaxDeals
	}
	engine, err := preferans.NewGame(deck, poolTarget, maxDeals)
	if err != nil {
		return err
	}
	_, err = s.Store.Update(ctx, gameID, func(current *GameRecord) error {
		if current.Started {
			return nil
		}
		if effectiveLifecycle(*current) != LifecycleLobby {
			return ErrGameClosed
		}
		if len(current.Players) != preferans.PlayerCount {
			return ErrNeedThreePlayers
		}
		if !playersReadyAndReserved(*current) {
			return ErrPlayerNotReady
		}
		current.Engine = engine
		current.Started = true
		current.Lifecycle = LifecycleActive
		current.LobbyExpiresAt = time.Time{}
		current.ReservationError = ""
		now := s.Now().UTC()
		refreshActiveGameExpiry(current, now)
		current.UpdatedAt = now
		return nil
	})
	if err != nil {
		return err
	}
	return s.ResumeGame(ctx, gameID)
}

func (s *Service) Act(
	ctx context.Context,
	gameID, userID, actionID string,
	expectedTurnNonce int64,
) (View, error) {
	action, err := preferans.ParseActionID(actionID)
	if err != nil {
		return View{}, err
	}
	if err = s.expireActiveGameIfDue(ctx, gameID); err != nil {
		return View{}, err
	}
	_, err = s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if !game.Started || effectiveLifecycle(*game) != LifecycleActive {
			if game.Started {
				return ErrGameClosed
			}
			return ErrNotInLobby
		}
		seat := playerSeat(game.Players, userID)
		if seat < 0 {
			return ErrPlayerNotFound
		}
		if !game.Players[seat].IsHuman() {
			return ErrPlayerNotFound
		}
		if game.TurnNonce != expectedTurnNonce {
			return ErrStaleAction
		}
		if err := game.Engine.Apply(seat, action); err != nil {
			return err
		}
		game.TurnNonce++
		game.TurnDeadline = time.Time{}
		// A fallback warning survives the whole adjacent robot chain and is
		// visible on the human's current card. Their next successful move is
		// the bounded acknowledgement boundary.
		game.LastAIWarning = ""
		game.LastAIWarningData = nil
		now := s.Now().UTC()
		refreshActiveGameExpiry(game, now)
		game.UpdatedAt = now
		return nil
	})
	if err != nil {
		return View{}, err
	}
	resumeErr := s.ResumeGame(ctx, gameID)
	view, viewErr := s.loadView(ctx, gameID, userID)
	if viewErr != nil {
		return View{}, viewErr
	}
	if resumeErr != nil {
		// The submitted action is already durable. Return its current view
		// together with the retryable follow-up error so a host can refresh
		// every player's card and enqueue ResumeGame without replaying it.
		return view, fmt.Errorf(
			"%w: resume committed preferans action: %w",
			ErrProgressPending,
			resumeErr,
		)
	}
	return view, nil
}

func (s *Service) GetView(ctx context.Context, gameID, userID string) (View, error) {
	// Expiry/refund failures are represented durably in EconomyWarning. Reads
	// must remain available so players can see that compensation is pending.
	_ = s.expireLobbyIfDue(ctx, gameID)
	_ = s.expireActiveGameIfDue(ctx, gameID)
	// Reads are also a safe recovery edge for a committed action whose robot
	// continuation or durable timer scheduling failed. Keep the read itself
	// available; hosts that need the error call ResumeGame explicitly.
	_ = s.ResumeGame(ctx, gameID)
	return s.loadView(ctx, gameID, userID)
}

func (s *Service) loadView(ctx context.Context, gameID, userID string) (View, error) {
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return View{}, err
	}
	return viewFor(record, userID)
}

func (s *Service) HumanViews(ctx context.Context, gameID string) ([]View, error) {
	// Keep cards refreshable while an expired lobby's refund is retrying.
	_ = s.expireLobbyIfDue(ctx, gameID)
	_ = s.expireActiveGameIfDue(ctx, gameID)
	_ = s.ResumeGame(ctx, gameID)
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return nil, err
	}
	var views []View
	for _, player := range record.Players {
		if !player.IsHuman() || player.MessageID == 0 {
			continue
		}
		view, err := viewFor(record, player.UserID)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func requireLobbyHost(game *GameRecord, userID string) error {
	if game.Started {
		return ErrNotInLobby
	}
	if effectiveLifecycle(*game) != LifecycleLobby {
		return ErrGameClosed
	}
	if game.HostUserID != userID {
		return ErrNotHost
	}
	return nil
}

func requireMutableLobbyHost(game *GameRecord, userID string) error {
	if err := requireLobbyHost(game, userID); err != nil {
		return err
	}
	if game.StakeCoins > 0 || anyStakeReserved(game.StakeReserved) {
		return ErrStakeLocked
	}
	if effectiveReservationStatus(*game) != ReservationOpen {
		return ErrStakeLocked
	}
	for _, player := range game.Players {
		if player.IsHuman() && player.Ready {
			return ErrStakeLocked
		}
	}
	return nil
}

func normalizeRobotNames(players []Player) {
	randomIndex := 0
	aiCounts := make(map[AIModel]int, 3)
	for _, player := range players {
		if player.Kind == PlayerAI {
			aiCounts[player.AIModel]++
		}
	}
	aiIndexes := make(map[AIModel]int, len(aiCounts))
	for i := range players {
		player := &players[i]
		switch player.Kind {
		case PlayerRandom:
			randomIndex++
			switch randomIndex {
			case 1:
				player.Name = "Randomer"
			case 2:
				player.Name = "Randomus"
			default:
				player.Name = fmt.Sprintf("Random %d", randomIndex)
			}
		case PlayerAI:
			baseName := aiModelName(player.AIModel)
			if aiCounts[player.AIModel] <= 1 {
				player.Name = baseName
				continue
			}
			aiIndexes[player.AIModel]++
			player.Name = fmt.Sprintf("%s %d", baseName, aiIndexes[player.AIModel])
		}
	}
}

func aiModelName(model AIModel) string {
	value := string(model)
	if value == "" {
		return "AI"
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

type cryptoSource struct{}

func (cryptoSource) Intn(n int) (int, error) {
	if n <= 0 {
		return 0, errors.New("random bound must be positive")
	}
	value, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}

var idEncoding = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

func newGameID() string {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		panic("preferans: cannot create game ID: " + err.Error())
	}
	return strings.ToLower(idEncoding.EncodeToString(buf))
}
