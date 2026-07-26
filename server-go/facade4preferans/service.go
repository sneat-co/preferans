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

	"github.com/sneat-games/preferans/server-go/preferans"
)

type Service struct {
	Store            Store
	Wallet           CoinWallet
	Invites          InvitePort
	AI               AIClient
	AIAttemptTimeout time.Duration
	Scheduler        TimeoutScheduler
	LobbyScheduler   LobbyExpiryScheduler
	Random           IntnSource
	Now              func() time.Time
}

const DefaultMaxStakeCoins = 50
const RobotMaxStakeCoins = 100

func New(store Store, wallet CoinWallet, invites InvitePort, ai AIClient) *Service {
	return &Service{
		Store: store, Wallet: wallet, Invites: invites, AI: ai,
		AIAttemptTimeout: DefaultAIAttemptTimeout,
		Random:           cryptoSource{},
		Now:              time.Now,
	}
}

func (s *Service) CreateGame(ctx context.Context, host Player, pointsPerCoin int) (View, error) {
	if host.UserID == "" {
		return View{}, errors.New("host user ID is required")
	}
	if pointsPerCoin <= 0 {
		return View{}, ErrInvalidRate
	}
	if s.Wallet == nil {
		return View{}, errors.New("preferans: coin wallet is not configured")
	}
	host.Kind = PlayerHuman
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
		player := Player{Kind: kind, MaxStakeCoins: RobotMaxStakeCoins, Ready: true}
		switch kind {
		case PlayerRandom:
			player.UserID = fmt.Sprintf("robot:random:%d", number)
			player.Name = "🎲 Random"
		case PlayerAI:
			if model != ModelHaiku && model != ModelSonnet && model != ModelOpus {
				return fmt.Errorf("unknown AI model %q", model)
			}
			player.UserID = fmt.Sprintf("robot:%s:%d", model, number)
			player.Name = "🤖 " + strings.ToUpper(string(model[:1])) + string(model[1:])
			player.AIModel = model
		default:
			return fmt.Errorf("unsupported robot kind %q", kind)
		}
		game.Players = append(game.Players, player)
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

func (s *Service) SetPlayerMessage(ctx context.Context, gameID, userID string, chatID int64, messageID int) (View, error) {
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
	engine, err := preferans.NewGame(deck, 10, 100)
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
		current.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return err
	}
	if err = s.advanceRobots(ctx, gameID); err != nil {
		return err
	}
	if err = s.armTurnTimer(ctx, gameID); err != nil {
		return err
	}
	return nil
}

func (s *Service) Act(ctx context.Context, gameID, userID, actionID string) (View, error) {
	action, err := preferans.ParseActionID(actionID)
	if err != nil {
		return View{}, err
	}
	_, err = s.Store.Update(ctx, gameID, func(game *GameRecord) error {
		if !game.Started {
			return ErrNotInLobby
		}
		seat := playerSeat(game.Players, userID)
		if seat < 0 {
			return ErrPlayerNotFound
		}
		if !game.Players[seat].IsHuman() {
			return ErrPlayerNotFound
		}
		if err := game.Engine.Apply(seat, action); err != nil {
			return err
		}
		game.TurnNonce++
		game.TurnDeadline = time.Time{}
		game.UpdatedAt = s.Now().UTC()
		return nil
	})
	if err != nil {
		return View{}, err
	}
	if err = s.advanceRobots(ctx, gameID); err != nil {
		return View{}, err
	}
	if err = s.armTurnTimer(ctx, gameID); err != nil {
		return View{}, err
	}
	return s.GetView(ctx, gameID, userID)
}

func (s *Service) GetView(ctx context.Context, gameID, userID string) (View, error) {
	// Expiry/refund failures are represented durably in EconomyWarning. Reads
	// must remain available so players can see that compensation is pending.
	_ = s.expireLobbyIfDue(ctx, gameID)
	record, err := s.Store.Get(ctx, gameID)
	if err != nil {
		return View{}, err
	}
	return viewFor(record, userID)
}

func (s *Service) HumanViews(ctx context.Context, gameID string) ([]View, error) {
	// Keep cards refreshable while an expired lobby's refund is retrying.
	_ = s.expireLobbyIfDue(ctx, gameID)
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
