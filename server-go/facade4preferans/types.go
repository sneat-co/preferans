// Copyright 2026 Sneat.app

package facade4preferans

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/sneat-co/preferans/server-go/preferans"
)

var (
	ErrGameNotFound      = errors.New("preferans: game not found")
	ErrLobbyFull         = errors.New("preferans: lobby already has three players")
	ErrNotInLobby        = errors.New("preferans: game is not in the lobby")
	ErrNotHost           = errors.New("preferans: only the host can do that")
	ErrPlayerNotFound    = errors.New("preferans: player is not in this game")
	ErrPlayerNotReady    = errors.New("preferans: every human must open and ready their game card")
	ErrNeedThreePlayers  = errors.New("preferans: exactly three players are required")
	ErrAIUnavailable     = errors.New("preferans: AI is not configured")
	ErrConcurrentUpdate  = errors.New("preferans: game changed concurrently")
	ErrAlreadyJoined     = errors.New("preferans: player already joined")
	ErrInvalidRate       = errors.New("preferans: points per coin must be positive")
	ErrInvalidStake      = errors.New("preferans: stake must be positive")
	ErrStakeLocked       = errors.New("preferans: stakes are already being reserved")
	ErrGameClosed        = errors.New("preferans: game is closed")
	ErrInvalidTimer      = errors.New("preferans: invalid move timer setting")
	ErrTimerUnavailable  = errors.New("preferans: move timer scheduler is not configured")
	ErrInvalidHandLayout = errors.New("preferans: invalid hand layout")
	ErrInvalidLocale     = errors.New("preferans: invalid player locale")
	ErrInviteNotFound    = errors.New("preferans: invitation was not found")
	ErrInviteInvalid     = errors.New("preferans: invitation is invalid")
	ErrInviteExpired     = errors.New("preferans: invitation has expired")
	ErrInviteFull        = errors.New("preferans: invitation is full")
	ErrInviteInactive    = errors.New("preferans: invitation is no longer active")
	ErrInviteNotOwner    = errors.New("preferans: invitation is not owned by this user")
	// ErrProgressPending means the requested move is already committed, but a
	// retryable robot/timer/lifecycle continuation still needs ResumeGame.
	ErrProgressPending = errors.New("preferans: committed game progress needs retry")
	ErrStaleAction     = errors.New("preferans: stale game action")
)

type PlayerKind string

const (
	PlayerHuman  PlayerKind = "human"
	PlayerRandom PlayerKind = "random"
	PlayerAI     PlayerKind = "ai"
)

type AIModel string

const (
	ModelHaiku  AIModel = "haiku"
	ModelSonnet AIModel = "sonnet"
	ModelOpus   AIModel = "opus"
)

func (m AIModel) APIModel() string {
	switch m {
	case ModelSonnet:
		return "claude-sonnet-4-6"
	case ModelOpus:
		return "claude-opus-4-8"
	default:
		return "claude-haiku-4-5"
	}
}

type AIWarningCode string

const (
	AIWarningInvalidResponses  AIWarningCode = "invalid_responses"
	AIWarningTransportFailures AIWarningCode = "transport_failures"
	// AIWarningFallback is used only for an unrecognized warning persisted by
	// an older release. It deliberately carries no raw prose into the UI.
	AIWarningFallback AIWarningCode = "fallback"
)

type AIWarning struct {
	Code              AIWarningCode `json:"code"`
	Model             AIModel       `json:"model,omitempty"`
	Attempts          int           `json:"attempts,omitempty"`
	TransportFailures int           `json:"transportFailures,omitempty"`
}

// AutoMoveNotice is durable, locale-neutral timeout data. Action retains the
// domain kind and its contract/card value; LastAutoMove remains only as a
// compatibility reader for records created before this structure existed.
type AutoMoveNotice struct {
	PlayerName string           `json:"playerName"`
	Action     preferans.Action `json:"action"`
}

func (n AutoMoveNotice) Valid() bool {
	if strings.TrimSpace(n.PlayerName) == "" {
		return false
	}
	_, err := preferans.ParseActionID(n.Action.ID())
	return err == nil
}

func (w AIWarning) Empty() bool { return w.Code == "" }

func (w AIWarning) Valid() bool {
	switch w.Code {
	case AIWarningInvalidResponses:
		return w.Attempts > 0
	case AIWarningTransportFailures:
		return w.Attempts > 0 && w.TransportFailures > 0 &&
			w.TransportFailures <= w.Attempts
	case AIWarningFallback:
		return true
	default:
		return false
	}
}

type Player struct {
	UserID        string     `json:"userID"`
	Name          string     `json:"name"`
	Kind          PlayerKind `json:"kind"`
	AIModel       AIModel    `json:"aiModel,omitempty"`
	HandLayout    HandLayout `json:"handLayout,omitempty"`
	Locale        string     `json:"locale,omitempty"`
	MaxStakeCoins int        `json:"maxStakeCoins"`
	Ready         bool       `json:"ready"`
	ChatID        int64      `json:"chatID,omitempty"`
	MessageID     int        `json:"messageID,omitempty"`
}

func (p Player) IsHuman() bool { return p.Kind == PlayerHuman }

type GameRecord struct {
	ID                 string            `json:"id"`
	HostUserID         string            `json:"hostUserID"`
	Players            []Player          `json:"players"`
	PointsPerCoin      int               `json:"pointsPerCoin"`
	Lifecycle          GameLifecycle     `json:"lifecycle,omitempty"`
	StakeCoins         int               `json:"stakeCoins,omitempty"`
	IntendedStakeCoins int               `json:"intendedStakeCoins,omitempty"`
	ReservationStatus  ReservationStatus `json:"reservationStatus,omitempty"`
	ReservationError   string            `json:"reservationError,omitempty"`
	StakeAttempted     [3]bool           `json:"stakeAttempted,omitempty"`
	StakeReserved      [3]bool           `json:"stakeReserved,omitempty"`
	StakeRefunded      [3]bool           `json:"stakeRefunded,omitempty"`
	LobbyExpiresAt     time.Time         `json:"lobbyExpiresAt,omitempty"`
	ActiveExpiryNonce  int64             `json:"activeExpiryNonce,omitempty"`
	ActiveExpiresAt    time.Time         `json:"activeExpiresAt,omitempty"`
	ClosedAt           time.Time         `json:"closedAt,omitempty"`
	CloseReason        CloseReason       `json:"closeReason,omitempty"`
	MoveTimeout        int               `json:"moveTimeoutSeconds,omitempty"`
	AWOLStrategy       AWOLStrategy      `json:"awolStrategy,omitempty"`
	TurnNonce          int64             `json:"turnNonce,omitempty"`
	TurnDeadline       time.Time         `json:"turnDeadline,omitempty"`
	InviteID           string            `json:"inviteID,omitempty"`
	InlineInvites      []InlineInvite    `json:"inlineInvites,omitempty"`
	Engine             preferans.Game    `json:"engine"`
	Started            bool              `json:"started"`
	Settled            bool              `json:"settled"`
	CoinDeltas         [3]int            `json:"coinDeltas"`
	SettlementStatus   SettlementStatus  `json:"settlementStatus,omitempty"`
	SettlementError    string            `json:"settlementError,omitempty"`
	PayoutAwarded      [3]bool           `json:"payoutAwarded,omitempty"`
	// LastAIWarning is retained only to read records persisted before warning
	// data became structured. New robot moves clear it.
	LastAIWarning     string          `json:"lastAIWarning,omitempty"`
	LastAIWarningData *AIWarning      `json:"lastAIWarningData,omitempty"`
	LastAutoMove      string          `json:"lastAutoMove,omitempty"`
	LastAutoMoveData  *AutoMoveNotice `json:"lastAutoMoveData,omitempty"`
	Revision          int64           `json:"revision"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

// InlineInvite associates a Telegram inline invitation selected by the host
// with this game. inline_message_id is opaque and intentionally replaces any
// need to know which chat received the selected result.
type InlineInvite struct {
	InviteID        string `json:"inviteID"`
	InlineMessageID string `json:"inlineMessageID"`
	Locale          string `json:"locale,omitempty"`
}

const maxInlineInvitesPerGame = 16

func (r GameRecord) Validate() error {
	if r.ID == "" || r.HostUserID == "" || len(r.Players) == 0 || len(r.Players) > preferans.PlayerCount {
		return errors.New("invalid preferans game record")
	}
	if r.PointsPerCoin <= 0 {
		return ErrInvalidRate
	}
	if r.StakeCoins < 0 {
		return ErrInvalidStake
	}
	if r.IntendedStakeCoins < 0 {
		return ErrInvalidStake
	}
	if !r.Lifecycle.Valid() {
		return errors.New("preferans: invalid lifecycle")
	}
	if !r.ReservationStatus.Valid() {
		return errors.New("preferans: invalid reservation status")
	}
	if !r.SettlementStatus.Valid() {
		return errors.New("preferans: invalid settlement status")
	}
	if r.LastAIWarningData != nil && !r.LastAIWarningData.Valid() {
		return errors.New("preferans: invalid structured AI warning")
	}
	if r.LastAutoMoveData != nil && !r.LastAutoMoveData.Valid() {
		return errors.New("preferans: invalid structured automatic move")
	}
	for _, player := range r.Players {
		if player.MaxStakeCoins <= 0 {
			return ErrInvalidStake
		}
		if !player.HandLayout.Valid() {
			return ErrInvalidHandLayout
		}
		if !validLocale(player.Locale) {
			return ErrInvalidLocale
		}
	}
	if len(r.InlineInvites) > maxInlineInvitesPerGame {
		return errors.New("preferans: too many inline invitations")
	}
	seenInlineMessages := make(map[string]struct{}, len(r.InlineInvites))
	for _, invite := range r.InlineInvites {
		if invite.InviteID == "" || invite.InlineMessageID == "" {
			return errors.New("preferans: invalid inline invitation")
		}
		if !validLocale(invite.Locale) {
			return ErrInvalidLocale
		}
		if _, exists := seenInlineMessages[invite.InlineMessageID]; exists {
			return errors.New("preferans: duplicate inline invitation")
		}
		seenInlineMessages[invite.InlineMessageID] = struct{}{}
	}
	if r.MoveTimeout != 0 && (r.MoveTimeout < 15 || r.MoveTimeout > 600) {
		return ErrInvalidTimer
	}
	if r.AWOLStrategy != "" && r.AWOLStrategy != AWOLRandom && r.AWOLStrategy != AWOLWorst {
		return ErrInvalidTimer
	}
	return nil
}

type Store interface {
	Create(ctx context.Context, game GameRecord) error
	Get(ctx context.Context, gameID string) (GameRecord, error)
	Update(ctx context.Context, gameID string, apply func(*GameRecord) error) (GameRecord, error)
}

// CoinWallet intentionally matches Sneat's shared gamecoins adapter.
type CoinWallet interface {
	EnsureDailyAllowance(ctx context.Context, userID string) error
	Balance(ctx context.Context, userID string) (int, error)
	Stake(ctx context.Context, userID string, amount int, idemKey string) error
	Award(ctx context.Context, userID string, amount int, idemKey string) error
}

type Invite struct {
	ID    string
	Token string
}

// InviteShare is the private result of resolving an invite for its owner. The
// token is returned only after the adapter has authenticated the owner; it is
// used to render the recipient's deep-link join button, never in an inline
// query.
type InviteShare struct {
	Invite
	GameID string
}

type InvitePort interface {
	Mint(ctx context.Context, gameID, ownerUserID string) (Invite, error)
	Resolve(ctx context.Context, inviteID, token string) (gameID string, err error)
	ResolveForOwner(ctx context.Context, inviteID, ownerUserID string) (InviteShare, error)
	Accept(ctx context.Context, inviteID, token, userID string) error
}

type AIRequest struct {
	Model     string
	Product   string
	UserID    string
	Purpose   string
	System    string
	Prompt    string
	MaxTokens int
}

type AIClient interface {
	Complete(ctx context.Context, request AIRequest) (string, error)
}

type IntnSource = preferans.IntnSource

type AWOLStrategy string

const (
	AWOLRandom AWOLStrategy = "random"
	AWOLWorst  AWOLStrategy = "worst"
)

// HandLayout is a viewer-private presentation preference. It belongs to the
// player record rather than the shared engine so one player can change their
// hand without changing what the other players see.
type HandLayout string

const (
	HandLayoutSingleRow HandLayout = "single"
	HandLayoutBySuit    HandLayout = "suits"
	HandLayoutTable     HandLayout = "table"

	// DefaultHandLayout favors quick suit scanning on narrow Telegram screens.
	DefaultHandLayout = HandLayoutBySuit
)

func (l HandLayout) Valid() bool {
	switch l {
	case "", HandLayoutSingleRow, HandLayoutBySuit, HandLayoutTable:
		return true
	default:
		return false
	}
}

func effectiveHandLayout(layout HandLayout) HandLayout {
	if layout == "" {
		return DefaultHandLayout
	}
	return layout
}

const (
	LocaleEnglish = "en"
	LocaleRussian = "ru"
)

func normalizeLocale(locale string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), LocaleRussian) {
		return LocaleRussian
	}
	return LocaleEnglish
}

func effectiveLocale(locale string) string {
	if locale == LocaleRussian {
		return LocaleRussian
	}
	return LocaleEnglish
}

func validLocale(locale string) bool {
	switch locale {
	case "", LocaleEnglish, LocaleRussian:
		return true
	default:
		return false
	}
}

type TimeoutScheduler interface {
	ScheduleTurnTimeout(ctx context.Context, gameID string, turnNonce int64, dueAt time.Time) error
}

type LobbyExpiryScheduler interface {
	ScheduleLobbyExpiry(ctx context.Context, gameID string, expiresAt time.Time) error
}

type ActiveGameExpiryScheduler interface {
	ScheduleActiveGameExpiry(
		ctx context.Context,
		gameID string,
		expiryNonce int64,
		expiresAt time.Time,
	) error
}

type GameLifecycle string

const (
	LifecycleLobby     GameLifecycle = "lobby"
	LifecycleActive    GameLifecycle = "active"
	LifecycleFinished  GameLifecycle = "finished"
	LifecycleCancelled GameLifecycle = "cancelled"
	LifecycleExpired   GameLifecycle = "expired"
)

func (s GameLifecycle) Valid() bool {
	switch s {
	case "", LifecycleLobby, LifecycleActive, LifecycleFinished, LifecycleCancelled, LifecycleExpired:
		return true
	default:
		return false
	}
}

type CloseReason string

const (
	CloseReasonHostCancelled  CloseReason = "host_cancelled"
	CloseReasonLobbyExpired   CloseReason = "lobby_expired"
	CloseReasonGameInactivity CloseReason = "game_inactivity"
)

type ReservationStatus string

const (
	ReservationOpen      ReservationStatus = "open"
	ReservationReserving ReservationStatus = "reserving"
	ReservationReserved  ReservationStatus = "reserved"
	ReservationRefunding ReservationStatus = "refunding"
	ReservationRefunded  ReservationStatus = "refunded"
)

func (s ReservationStatus) Valid() bool {
	switch s {
	case "", ReservationOpen, ReservationReserving, ReservationReserved, ReservationRefunding, ReservationRefunded:
		return true
	default:
		return false
	}
}

type SettlementStatus string

const (
	SettlementNone    SettlementStatus = "none"
	SettlementPending SettlementStatus = "pending"
	SettlementSettled SettlementStatus = "settled"
)

func (s SettlementStatus) Valid() bool {
	switch s {
	case "", SettlementNone, SettlementPending, SettlementSettled:
		return true
	default:
		return false
	}
}

type ActionView struct {
	ID    string
	Label string
	// Kind and Value are the locale-neutral action contract. Value is a
	// contract code for bid/declare and a card code for discard/play.
	Kind  string
	Value string
}

type AutoMoveView struct {
	PlayerName string
	Action     ActionView
}

type PlayerView struct {
	Seat             int
	UserID           string
	Name             string
	Kind             PlayerKind
	AIModel          AIModel
	MaxStakeCoins    int
	CardReady        bool
	Ready            bool
	Reserved         bool
	Pool             int
	Mountain         int
	Whists           int
	WhistsByOpponent [3]int
	Tricks           int
	CoinDelta        int
}

type PlayedCardView struct {
	Name string
	Card string
}

// VisibleHandView contains only cards the engine permits this viewer to know.
// Controlled is true when the viewer must currently choose a card from this
// hand (the passer's hand during an open whist).
type VisibleHandView struct {
	Seat       int
	Name       string
	Cards      []string
	IsOwn      bool
	IsOpen     bool
	Controlled bool
}

type DealSummaryView struct {
	Deal     int
	Contract string
	Declarer string
	Tricks   [3]int
	Reason   preferans.DealEndReason
}

type AIWarningView struct {
	Code              AIWarningCode
	Model             AIModel
	Attempts          int
	TransportFailures int
}

type View struct {
	GameID             string
	HostUserID         string
	ViewerUserID       string
	ChatID             int64
	MessageID          int
	Phase              string
	Started            bool
	Finished           bool
	Settled            bool
	Lifecycle          GameLifecycle
	ReservationStatus  ReservationStatus
	SettlementStatus   SettlementStatus
	LobbyExpiresAt     time.Time
	CloseReason        CloseReason
	EconomyWarning     string
	Deal               int
	PoolTarget         int
	PointsPerCoin      int
	StakeCoins         int
	MoveTimeout        int
	AWOLStrategy       AWOLStrategy
	TurnNonce          int64
	TurnDeadline       time.Time
	Players            []PlayerView
	HandLayout         HandLayout
	Locale             string
	Hand               []string
	VisibleHands       []VisibleHandView
	Talon              []string
	TalonOwner         string
	Discarded          int
	Contract           string
	HighestBid         string
	HighestBidder      string
	PreviousBid        string
	PreviousBidder     string
	Declarer           string
	Turn               string
	TurnHand           string
	WhistMode          preferans.WhistMode
	HalfWhistOfferedBy string
	DefenseController  string
	TrickNumber        int
	CurrentTrick       []PlayedCardView
	LastTrick          []PlayedCardView
	LegalActions       []ActionView
	LastDeal           *DealSummaryView
	// DealHistory is newest first for direct Telegram rendering.
	DealHistory      []DealSummaryView
	LastAIWarning    *AIWarningView
	LastAutoMove     string
	LastAutoMoveData *AutoMoveView
	InlineInvites    []InlineInvite
	IsHost           bool
	CanInvite        bool
	CanStart         bool
	CanCancel        bool
}
