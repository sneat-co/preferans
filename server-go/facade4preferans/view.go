// Copyright 2026 Sneat.app

package facade4preferans

import (
	"fmt"
	"strings"

	"github.com/sneat-co/preferans/server-go/preferans"
)

func viewFor(record GameRecord, viewerUserID string) (View, error) {
	viewerSeat := playerSeat(record.Players, viewerUserID)
	if viewerSeat < 0 {
		return View{}, ErrPlayerNotFound
	}
	engine := record.Engine
	lifecycle := effectiveLifecycle(record)
	reservationStatus := effectiveReservationStatus(record)
	settlementStatus := effectiveSettlementStatus(record)
	view := View{
		GameID:            record.ID,
		HostUserID:        record.HostUserID,
		ViewerUserID:      viewerUserID,
		ChatID:            record.Players[viewerSeat].ChatID,
		MessageID:         record.Players[viewerSeat].MessageID,
		Started:           record.Started,
		Finished:          record.Started && engine.IsFinished(),
		Settled:           record.Settled,
		Lifecycle:         lifecycle,
		ReservationStatus: reservationStatus,
		SettlementStatus:  settlementStatus,
		LobbyExpiresAt:    record.LobbyExpiresAt,
		CloseReason:       record.CloseReason,
		EconomyWarning:    economyWarningFor(record, reservationStatus),
		PoolTarget:        engine.PoolTarget,
		PointsPerCoin:     record.PointsPerCoin,
		StakeCoins:        record.StakeCoins,
		MoveTimeout:       record.MoveTimeout,
		AWOLStrategy:      record.AWOLStrategy,
		TurnNonce:         record.TurnNonce,
		TurnDeadline:      record.TurnDeadline,
		LastAIWarning:     aiWarningView(record),
		LastAutoMove:      record.LastAutoMove,
		LastAutoMoveData:  autoMoveView(record.LastAutoMoveData),
		InlineInvites:     append([]InlineInvite(nil), record.InlineInvites...),
		HandLayout:        effectiveHandLayout(record.Players[viewerSeat].HandLayout),
		Locale:            effectiveLocale(record.Players[viewerSeat].Locale),
		IsHost:            record.HostUserID == viewerUserID,
		CanInvite: lifecycle == LifecycleLobby &&
			reservationStatus == ReservationOpen &&
			len(record.Players) < preferans.PlayerCount,
		CanCancel: lifecycle == LifecycleLobby && record.HostUserID == viewerUserID,
	}
	if !record.Started {
		view.Phase = string(lifecycle)
		view.CanStart = view.IsHost &&
			lifecycle == LifecycleLobby &&
			playersReadyAndReserved(record)
		for seat, player := range record.Players {
			view.Players = append(view.Players, PlayerView{
				Seat: seat, UserID: player.UserID, Name: player.Name, Kind: player.Kind,
				AIModel: player.AIModel, MaxStakeCoins: player.MaxStakeCoins,
				CardReady: !player.IsHuman() || player.MessageID != 0,
				Ready:     player.Ready,
				Reserved: !player.IsHuman() ||
					(record.StakeReserved[seat] && !record.StakeRefunded[seat]),
			})
		}
		return view, nil
	}

	view.Phase = string(engine.Phase)
	view.Deal = engine.Deal
	view.TrickNumber = engine.TrickNumber + 1
	if engine.Contract.Valid() {
		view.Contract = engine.Contract.Label()
	}
	if engine.Auction.Highest.Valid() {
		view.HighestBid = engine.Auction.Highest.Label()
		if engine.Auction.HighestBidder >= 0 && engine.Auction.HighestBidder < len(record.Players) {
			view.HighestBidder = record.Players[engine.Auction.HighestBidder].Name
		}
		if previousBid, previousBidder, ok := previousLowerBid(engine.Auction); ok {
			view.PreviousBid = previousBid.Label()
			if previousBidder >= 0 && previousBidder < len(record.Players) {
				view.PreviousBidder = record.Players[previousBidder].Name
			}
		}
	}
	if engine.Declarer >= 0 && engine.Declarer < len(record.Players) {
		view.Declarer = record.Players[engine.Declarer].Name
	}
	if engine.Current >= 0 && engine.Current < len(record.Players) {
		view.Turn = record.Players[engine.Current].Name
	}
	if engine.CurrentHand >= 0 && engine.CurrentHand < len(record.Players) {
		view.TurnHand = record.Players[engine.CurrentHand].Name
	}
	view.WhistMode = engine.WhistMode
	if engine.HalfWhistOfferedBy >= 0 && engine.HalfWhistOfferedBy < len(record.Players) {
		view.HalfWhistOfferedBy = record.Players[engine.HalfWhistOfferedBy].Name
	}
	if engine.DefenseController >= 0 && engine.DefenseController < len(record.Players) {
		view.DefenseController = record.Players[engine.DefenseController].Name
	}
	for _, card := range engine.Hands[viewerSeat] {
		view.Hand = append(view.Hand, card.Emoji())
	}
	view.VisibleHands = visibleHandViews(record, viewerSeat)
	view.Discarded = len(engine.Discard)
	view.Talon = visibleTalon(engine)
	if len(view.Talon) > 0 && engine.Declarer >= 0 && engine.Declarer < len(record.Players) {
		view.TalonOwner = record.Players[engine.Declarer].Name
	}
	view.CurrentTrick = playedCardViews(record, engine.CurrentTrick)
	view.LastTrick = playedCardViews(record, engine.LastTrick)
	if engine.LastDeal != nil {
		lastDeal := dealSummaryView(record.Players, *engine.LastDeal)
		view.LastDeal = &lastDeal
	}
	for i := len(engine.DealHistory) - 1; i >= 0; i-- {
		view.DealHistory = append(
			view.DealHistory,
			dealSummaryView(record.Players, engine.DealHistory[i]),
		)
	}
	for seat, player := range record.Players {
		score := engine.Scores[seat]
		totalWhists := 0
		for _, value := range score.Whists {
			totalWhists += value
		}
		view.Players = append(view.Players, PlayerView{
			Seat: seat, UserID: player.UserID, Name: player.Name, Kind: player.Kind,
			AIModel: player.AIModel, MaxStakeCoins: player.MaxStakeCoins,
			CardReady: !player.IsHuman() || player.MessageID != 0,
			Ready:     player.Ready, Reserved: !player.IsHuman() || record.StakeReserved[seat],
			Pool: score.Pool, Mountain: score.Mountain, Whists: totalWhists,
			WhistsByOpponent: score.Whists,
			Tricks:           engine.Tricks[seat], CoinDelta: record.CoinDeltas[seat],
		})
	}
	if lifecycle == LifecycleActive && engine.Current == viewerSeat {
		for _, action := range engine.LegalActions(viewerSeat) {
			view.LegalActions = append(view.LegalActions, actionView(action))
		}
	}
	return view, nil
}

func actionView(action preferans.Action) ActionView {
	view := ActionView{
		ID:    action.ID(),
		Label: action.Label(),
		Kind:  string(action.Type),
	}
	switch action.Type {
	case preferans.ActionBid, preferans.ActionDeclare:
		view.Value = action.Contract.Code()
	case preferans.ActionDiscard, preferans.ActionPlay:
		view.Value = action.Card.Code()
	}
	return view
}

func autoMoveView(notice *AutoMoveNotice) *AutoMoveView {
	if notice == nil || !notice.Valid() {
		return nil
	}
	return &AutoMoveView{
		PlayerName: notice.PlayerName,
		Action:     actionView(notice.Action),
	}
}

func dealSummaryView(players []Player, summary preferans.DealSummary) DealSummaryView {
	view := DealSummaryView{
		Deal:     summary.Deal,
		Contract: summary.Contract.Label(),
		Tricks:   summary.Tricks,
		Reason:   dealEndReason(summary),
	}
	if summary.Declarer >= 0 && summary.Declarer < len(players) {
		view.Declarer = players[summary.Declarer].Name
	}
	return view
}

func dealEndReason(summary preferans.DealSummary) preferans.DealEndReason {
	if summary.Reason.Valid() {
		return summary.Reason
	}
	// Exact mappings keep already-persisted games compatible without exposing
	// their English prose to a Russian presentation layer.
	switch summary.Description {
	case "All ten tricks were played.":
		return preferans.DealEndAllTricksPlayed
	case "Both defenders passed; the contract scores without play.":
		return preferans.DealEndDefendersPassed
	case "The defenders accepted a half-whist; the contract scores without play.":
		return preferans.DealEndHalfWhistAccepted
	default:
		return preferans.DealEndCompleted
	}
}

func aiWarningView(record GameRecord) *AIWarningView {
	warning := record.LastAIWarningData
	if warning == nil {
		warning = legacyAIWarning(record.LastAIWarning)
	}
	if warning == nil || warning.Empty() {
		return nil
	}
	return &AIWarningView{
		Code:              warning.Code,
		Model:             warning.Model,
		Attempts:          warning.Attempts,
		TransportFailures: warning.TransportFailures,
	}
}

func legacyAIWarning(value string) *AIWarning {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	for _, model := range []AIModel{ModelHaiku, ModelSonnet, ModelOpus} {
		if value == fmt.Sprintf(
			"%s AI failed to provide a legal move after %d attempts; random legal fallback used",
			model,
			maxAIValidationAttempts,
		) {
			return &AIWarning{
				Code:     AIWarningInvalidResponses,
				Model:    model,
				Attempts: maxAIValidationAttempts,
			}
		}
		for failures := 1; failures <= maxAIValidationAttempts; failures++ {
			if value == fmt.Sprintf(
				"%s AI had %d transport/timeout failures in %d attempts; random legal fallback used",
				model,
				failures,
				maxAIValidationAttempts,
			) {
				return &AIWarning{
					Code:              AIWarningTransportFailures,
					Model:             model,
					Attempts:          maxAIValidationAttempts,
					TransportFailures: failures,
				}
			}
		}
	}
	return &AIWarning{Code: AIWarningFallback}
}

// previousLowerBid returns the most recent non-pass bid that is strictly below
// the currently standing bid. Equal calls used by the forehand to hold a bid
// are intentionally skipped.
func previousLowerBid(auction preferans.Auction) (preferans.Contract, int, bool) {
	if !auction.Highest.Valid() {
		return preferans.Contract{}, 0, false
	}
	highestRank := auction.Highest.Rank()
	for i := len(auction.History) - 1; i >= 0; i-- {
		call := auction.History[i]
		if call.Action.Type != preferans.ActionBid ||
			!call.Action.Contract.Valid() ||
			call.Action.Contract.Rank() >= highestRank {
			continue
		}
		return call.Action.Contract, call.Seat, true
	}
	return preferans.Contract{}, 0, false
}

// economyWarningFor translates internal recovery diagnostics into stable,
// player-facing copy. ReservationError and SettlementError intentionally retain
// their full technical detail in storage for operators, but those details must
// never leak into a Telegram game card.
func economyWarningFor(record GameRecord, reservationStatus ReservationStatus) string {
	var warnings []string
	if record.ReservationError != "" {
		switch reservationStatus {
		case ReservationReserving:
			warnings = append(warnings,
				"Stake setup needs attention. It is safe to retry; completed reservations stay protected.")
		case ReservationReserved:
			if record.Started {
				warnings = append(warnings,
					"Stakes are reserved. A background game task is delayed; it is safe to retry.")
			} else {
				warnings = append(warnings,
					"Stakes are reserved, but the game has not started yet. The host can retry or cancel for a refund.")
			}
		case ReservationRefunding:
			warnings = append(warnings,
				"Coin refunds are still being processed. It is safe to retry.")
		default:
			warnings = append(warnings,
				"Automatic lobby maintenance is delayed. You can continue or cancel the lobby.")
		}
	}
	if record.SettlementError != "" {
		warnings = append(warnings,
			"The result is saved, but coin payouts are still being processed. It is safe to retry.")
	}
	return strings.Join(warnings, " ")
}

func visibleHandViews(record GameRecord, viewerSeat int) []VisibleHandView {
	engine := record.Engine
	hands := make([]VisibleHandView, 0, preferans.PlayerCount)
	for handSeat := 0; handSeat < preferans.PlayerCount && handSeat < len(record.Players); handSeat++ {
		if !engine.HandIsVisibleTo(viewerSeat, handSeat) {
			continue
		}
		cards := make([]string, len(engine.Hands[handSeat]))
		for i, card := range engine.Hands[handSeat] {
			cards[i] = card.Emoji()
		}
		hands = append(hands, VisibleHandView{
			Seat:   handSeat,
			Name:   record.Players[handSeat].Name,
			Cards:  cards,
			IsOwn:  viewerSeat == handSeat,
			IsOpen: engine.OpenHands[handSeat],
			Controlled: engine.Phase == preferans.PhasePlaying &&
				engine.Current == viewerSeat &&
				engine.CurrentHand == handSeat,
		})
	}
	return hands
}

func visibleTalon(game preferans.Game) []string {
	var cards []preferans.Card
	switch {
	case game.Contract.Kind == preferans.ContractAllPass:
		count := game.TrickNumber + 1
		if count > len(game.Talon) {
			count = len(game.Talon)
		}
		cards = game.Talon[:count]
	case game.Phase != preferans.PhaseBidding:
		cards = game.Talon
	}
	result := make([]string, len(cards))
	for i, card := range cards {
		result[i] = card.Emoji()
	}
	return result
}

func playedCardViews(record GameRecord, cards []preferans.PlayedCard) []PlayedCardView {
	result := make([]PlayedCardView, 0, len(cards))
	for _, play := range cards {
		name := fmt.Sprintf("Seat %d", play.Seat+1)
		if play.Seat >= 0 && play.Seat < len(record.Players) {
			name = record.Players[play.Seat].Name
		}
		result = append(result, PlayedCardView{Name: name, Card: play.Card.Emoji()})
	}
	return result
}

const maxAIPromptDealHistory = 5

func aiPrompt(record GameRecord, seat int, feedback []string) string {
	view, _ := viewFor(record, record.Players[seat].UserID)
	var b strings.Builder
	fmt.Fprintf(&b, "You are seat %d (%s) in a three-player Sochi Preferans game.\n", seat+1, record.Players[seat].Name)
	fmt.Fprintf(&b, "Deal %d. Phase: %s. Contract: %s. Highest bid: %s.\n", view.Deal, view.Phase, view.Contract, view.HighestBid)
	if view.WhistMode != preferans.WhistModeNone {
		fmt.Fprintf(&b, "Defense mode: %s.\n", view.WhistMode)
	}
	if view.TurnHand != "" && view.TurnHand != view.Turn {
		fmt.Fprintf(&b, "You are acting for %s and must play from that hand this turn.\n", view.TurnHand)
	}
	b.WriteString("Visible hands (no other cards are known):\n")
	for _, hand := range view.VisibleHands {
		qualifier := "private to you"
		if hand.IsOpen {
			qualifier = "open to all players"
		}
		if hand.Controlled {
			qualifier += "; you control this hand now"
		}
		fmt.Fprintf(&b, "- %s (seat %d; %s): %s\n",
			hand.Name, hand.Seat+1, qualifier, strings.Join(hand.Cards, " "))
	}
	if len(record.Engine.Auction.History) > 0 {
		b.WriteString("Auction history (oldest to newest):")
		for _, call := range record.Engine.Auction.History {
			label, ok := publicAuctionActionLabel(call.Action)
			if !ok {
				continue
			}
			fmt.Fprintf(&b, " %s=%s;", playerName(record, call.Seat), label)
		}
		b.WriteString("\n")
	}
	if len(view.LastTrick) > 0 {
		writePromptTrick(&b, "Last completed trick", view.LastTrick)
	}
	if len(view.CurrentTrick) > 0 {
		writePromptTrick(&b, "Current trick", view.CurrentTrick)
	}
	recentDeals := recentDealSummariesForAI(record.Engine)
	if len(recentDeals) > 0 {
		b.WriteString("Recent completed deals (oldest to newest):\n")
		for _, summary := range recentDeals {
			declarer := "none"
			if summary.Declarer >= 0 && summary.Declarer < len(record.Players) {
				declarer = record.Players[summary.Declarer].Name
			}
			fmt.Fprintf(
				&b,
				"- Deal %d: contract=%s; declarer=%s; tricks=%s:%d,%s:%d,%s:%d; reason=%s\n",
				summary.Deal,
				summary.Contract.Label(),
				declarer,
				playerName(record, 0),
				summary.Tricks[0],
				playerName(record, 1),
				summary.Tricks[1],
				playerName(record, 2),
				summary.Tricks[2],
				dealEndReason(summary),
			)
		}
	}
	b.WriteString("Scores:")
	for _, player := range view.Players {
		fmt.Fprintf(
			&b,
			" %s(pool=%d,mountain=%d,tricks=%d,whists_vs=",
			player.Name,
			player.Pool,
			player.Mountain,
			player.Tricks,
		)
		wroteOpponent := false
		for opponentSeat, whists := range player.WhistsByOpponent {
			if opponentSeat == player.Seat {
				continue
			}
			if wroteOpponent {
				b.WriteString("|")
			}
			fmt.Fprintf(&b, "%s:%d", playerName(record, opponentSeat), whists)
			wroteOpponent = true
		}
		b.WriteString(");")
	}
	b.WriteString("\nLegal action IDs (choose exactly one):")
	for _, action := range view.LegalActions {
		fmt.Fprintf(&b, "\n- %s — %s", action.ID, action.Label)
	}
	for _, hint := range feedback {
		fmt.Fprintf(&b, "\nPrevious attempt failed: %s", hint)
	}
	b.WriteString("\nReturn only JSON: {\"action\":\"<one exact legal action ID>\"}.")
	return b.String()
}

func publicAuctionActionLabel(action preferans.Action) (string, bool) {
	switch action.Type {
	case preferans.ActionPass:
		return "Pass", true
	case preferans.ActionBid:
		if action.Contract.Valid() {
			return action.Contract.Label(), true
		}
	}
	return "", false
}

func writePromptTrick(b *strings.Builder, label string, trick []PlayedCardView) {
	b.WriteString(label)
	b.WriteString(":")
	for _, play := range trick {
		fmt.Fprintf(b, " %s=%s", play.Name, play.Card)
	}
	b.WriteString(".\n")
}

func recentDealSummariesForAI(game preferans.Game) []preferans.DealSummary {
	history := game.DealHistory
	if len(history) == 0 && game.LastDeal != nil {
		history = []preferans.DealSummary{*game.LastDeal}
	}
	if len(history) > maxAIPromptDealHistory {
		history = history[len(history)-maxAIPromptDealHistory:]
	}
	return history
}

func playerName(record GameRecord, seat int) string {
	if seat >= 0 && seat < len(record.Players) {
		return record.Players[seat].Name
	}
	return fmt.Sprintf("Seat %d", seat+1)
}

func playerSeat(players []Player, userID string) int {
	for seat, player := range players {
		if player.UserID == userID {
			return seat
		}
	}
	return -1
}
