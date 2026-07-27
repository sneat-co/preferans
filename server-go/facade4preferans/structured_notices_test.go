// Copyright 2026 Sneat.app

package facade4preferans

import (
	"fmt"
	"testing"

	"github.com/sneat-co/preferans/server-go/preferans"
)

func TestDealEndReasonMapsStructuredAndLegacySummaries(t *testing.T) {
	tests := []struct {
		name    string
		summary preferans.DealSummary
		want    preferans.DealEndReason
	}{
		{
			name:    "structured",
			summary: preferans.DealSummary{Reason: preferans.DealEndDefendersPassed},
			want:    preferans.DealEndDefendersPassed,
		},
		{
			name: "legacy all tricks",
			summary: preferans.DealSummary{
				Description: "All ten tricks were played.",
			},
			want: preferans.DealEndAllTricksPlayed,
		},
		{
			name: "legacy defenders passed",
			summary: preferans.DealSummary{
				Description: "Both defenders passed; the contract scores without play.",
			},
			want: preferans.DealEndDefendersPassed,
		},
		{
			name: "legacy half whist",
			summary: preferans.DealSummary{
				Description: "The defenders accepted a half-whist; the contract scores without play.",
			},
			want: preferans.DealEndHalfWhistAccepted,
		},
		{
			name:    "unknown legacy prose is hidden",
			summary: preferans.DealSummary{Description: "internal implementation detail"},
			want:    preferans.DealEndCompleted,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := dealEndReason(test.summary); got != test.want {
				t.Fatalf("dealEndReason() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestLegacyAIWarningsMapOnlyKnownExactFormats(t *testing.T) {
	for _, model := range []AIModel{ModelHaiku, ModelSonnet, ModelOpus} {
		invalid := legacyAIWarning(fmt.Sprintf(
			"%s AI failed to provide a legal move after %d attempts; random legal fallback used",
			model,
			maxAIValidationAttempts,
		))
		if invalid == nil ||
			invalid.Code != AIWarningInvalidResponses ||
			invalid.Model != model ||
			invalid.Attempts != maxAIValidationAttempts {
			t.Fatalf("invalid-response warning for %s = %+v", model, invalid)
		}

		for failures := 1; failures <= maxAIValidationAttempts; failures++ {
			transport := legacyAIWarning(fmt.Sprintf(
				"%s AI had %d transport/timeout failures in %d attempts; random legal fallback used",
				model,
				failures,
				maxAIValidationAttempts,
			))
			if transport == nil ||
				transport.Code != AIWarningTransportFailures ||
				transport.Model != model ||
				transport.Attempts != maxAIValidationAttempts ||
				transport.TransportFailures != failures {
				t.Fatalf("transport warning for %s/%d = %+v", model, failures, transport)
			}
		}
	}

	if warning := legacyAIWarning("sensitive legacy provider error"); warning == nil ||
		warning.Code != AIWarningFallback ||
		warning.Model != "" ||
		warning.Attempts != 0 {
		t.Fatalf("unknown legacy warning = %+v", warning)
	}
	if warning := legacyAIWarning(""); warning != nil {
		t.Fatalf("empty legacy warning = %+v", warning)
	}
}

func TestAIWarningViewPrefersStructuredDataAndHidesUnknownLegacyProse(t *testing.T) {
	structured := &AIWarning{
		Code:              AIWarningTransportFailures,
		Model:             ModelOpus,
		Attempts:          3,
		TransportFailures: 2,
	}
	view := aiWarningView(GameRecord{
		LastAIWarning:     "old sensitive provider prose",
		LastAIWarningData: structured,
	})
	if view == nil ||
		view.Code != structured.Code ||
		view.Model != structured.Model ||
		view.Attempts != structured.Attempts ||
		view.TransportFailures != structured.TransportFailures {
		t.Fatalf("structured warning view = %+v", view)
	}

	view = aiWarningView(GameRecord{LastAIWarning: "old sensitive provider prose"})
	if view == nil || view.Code != AIWarningFallback ||
		view.Model != "" || view.Attempts != 0 || view.TransportFailures != 0 {
		t.Fatalf("sanitized legacy warning view = %+v", view)
	}
}

func TestStructuredAIWarningValidation(t *testing.T) {
	for _, warning := range []AIWarning{
		{Code: AIWarningInvalidResponses, Model: ModelHaiku, Attempts: 3},
		{
			Code:              AIWarningTransportFailures,
			Model:             ModelSonnet,
			Attempts:          3,
			TransportFailures: 2,
		},
		{Code: AIWarningFallback},
	} {
		if !warning.Valid() {
			t.Errorf("warning should be valid: %+v", warning)
		}
	}
	for _, warning := range []AIWarning{
		{},
		{Code: AIWarningInvalidResponses},
		{Code: AIWarningTransportFailures, Attempts: 3},
		{
			Code:              AIWarningTransportFailures,
			Attempts:          2,
			TransportFailures: 3,
		},
	} {
		if warning.Valid() {
			t.Errorf("warning should be invalid: %+v", warning)
		}
	}
}

func TestViewMapsStructuredScoreHistoryWhistAndAutoMoveData(t *testing.T) {
	play := preferans.Action{
		Type: preferans.ActionPlay,
		Card: preferans.Card{Suit: preferans.Spades, Rank: preferans.Ace},
	}
	record := GameRecord{
		ID:            "structured-view",
		HostUserID:    "p0",
		Started:       true,
		PointsPerCoin: 10,
		Players: []Player{
			{UserID: "p0", Name: "Anna", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "p1", Name: "Boris", Kind: PlayerHuman, MaxStakeCoins: 50},
			{UserID: "p2", Name: "Clara", Kind: PlayerHuman, MaxStakeCoins: 50},
		},
		Engine: preferans.Game{
			Phase:              preferans.PhaseWhisting,
			Deal:               3,
			PoolTarget:         10,
			Current:            0,
			CurrentHand:        0,
			HalfWhistOfferedBy: 1,
			Scores: [3]preferans.Score{
				{Whists: [3]int{0, 12, 34}},
				{},
				{},
			},
			DealHistory: []preferans.DealSummary{
				{
					Deal: 1, Contract: preferans.GameContract(6, preferans.Spades),
					Declarer: 0,
					Tricks:   [3]int{6, 2, 2},
					Reason:   preferans.DealEndAllTricksPlayed,
				},
				{
					Deal: 2, Contract: preferans.GameContract(7, preferans.Hearts),
					Declarer: 1,
					Tricks:   [3]int{0, 7, 3},
					Reason:   preferans.DealEndDefendersPassed,
				},
			},
		},
		LastAutoMoveData: &AutoMoveNotice{PlayerName: "Anna", Action: play},
	}
	record.Engine.LastDeal = &record.Engine.DealHistory[1]

	view, err := viewFor(record, "p0")
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Players[0].WhistsByOpponent; got != [3]int{0, 12, 34} {
		t.Fatalf("pairwise whists = %v", got)
	}
	if view.Players[0].Whists != 46 {
		t.Fatalf("legacy aggregate whists = %d, want 46", view.Players[0].Whists)
	}
	if view.HalfWhistOfferedBy != "Boris" {
		t.Fatalf("half-whist offerer = %q, want Boris", view.HalfWhistOfferedBy)
	}
	if len(view.DealHistory) != 2 ||
		view.DealHistory[0].Deal != 2 ||
		view.DealHistory[0].Declarer != "Boris" ||
		view.DealHistory[0].Tricks != [3]int{0, 7, 3} ||
		view.DealHistory[1].Deal != 1 {
		t.Fatalf("newest-first deal history = %+v", view.DealHistory)
	}
	if view.LastDeal == nil ||
		view.LastDeal.Declarer != "Boris" ||
		view.LastDeal.Tricks != [3]int{0, 7, 3} {
		t.Fatalf("last deal = %+v", view.LastDeal)
	}
	if view.LastAutoMoveData == nil ||
		view.LastAutoMoveData.PlayerName != "Anna" ||
		view.LastAutoMoveData.Action.ID != play.ID() ||
		view.LastAutoMoveData.Action.Kind != string(preferans.ActionPlay) ||
		view.LastAutoMoveData.Action.Value != play.Card.Code() {
		t.Fatalf("structured auto-move = %+v", view.LastAutoMoveData)
	}
}

func TestMemoryStoreDeepClonesDealHistoryAndAutoMove(t *testing.T) {
	record := GameRecord{
		Engine: preferans.Game{
			DealHistory: []preferans.DealSummary{{Deal: 1}},
		},
		LastAutoMoveData: &AutoMoveNotice{
			PlayerName: "Anna",
			Action:     preferans.Action{Type: preferans.ActionPass},
		},
	}
	clone := cloneRecord(record)
	clone.Engine.DealHistory[0].Deal = 99
	clone.LastAutoMoveData.PlayerName = "Changed"

	if record.Engine.DealHistory[0].Deal != 1 {
		t.Fatalf("source deal history mutated: %+v", record.Engine.DealHistory)
	}
	if record.LastAutoMoveData.PlayerName != "Anna" {
		t.Fatalf("source automatic move mutated: %+v", record.LastAutoMoveData)
	}
}
