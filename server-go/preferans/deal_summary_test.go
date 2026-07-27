// Copyright 2026 Sneat.app

package preferans

import "testing"

func TestFinishDealPersistsStructuredReasonWithoutPlayerFacingProse(t *testing.T) {
	for _, reason := range []DealEndReason{
		DealEndAllTricksPlayed,
		DealEndDefendersPassed,
		DealEndHalfWhistAccepted,
		DealEndCompleted,
	} {
		t.Run(string(reason), func(t *testing.T) {
			game := Game{
				Deal:       7,
				PoolTarget: 10,
				Contract:   GameContract(6, Spades),
				Declarer:   0,
			}
			if err := game.finishDeal(reason); err != nil {
				t.Fatal(err)
			}
			if game.LastDeal == nil {
				t.Fatal("finishDeal did not create a summary")
			}
			if game.LastDeal.Reason != reason {
				t.Fatalf("reason = %q, want %q", game.LastDeal.Reason, reason)
			}
			if game.LastDeal.Description != "" {
				t.Fatalf("new summary persisted player-facing prose %q", game.LastDeal.Description)
			}
		})
	}
}

func TestDealEndReasonValidity(t *testing.T) {
	for _, reason := range []DealEndReason{
		DealEndAllTricksPlayed,
		DealEndDefendersPassed,
		DealEndHalfWhistAccepted,
		DealEndCompleted,
	} {
		if !reason.Valid() {
			t.Errorf("%q should be valid", reason)
		}
	}
	if DealEndReason("unknown").Valid() {
		t.Fatal("unknown deal-end reason must not be valid")
	}
	game := Game{
		Deal:       1,
		PoolTarget: 10,
		Contract:   GameContract(6, Spades),
		Declarer:   0,
	}
	if err := game.finishDeal(DealEndReason("unknown")); err != nil {
		t.Fatal(err)
	}
	if game.LastDeal == nil || game.LastDeal.Reason != DealEndCompleted {
		t.Fatalf("unknown reason was not normalized: %+v", game.LastDeal)
	}
}

func TestDealHistoryIsBoundedAndChronological(t *testing.T) {
	game := Game{
		PoolTarget: 10_000,
		Contract:   GameContract(6, Spades),
		Declarer:   0,
		Tricks:     [3]int{6, 2, 2},
	}
	completedDeals := MaxDealHistoryLength + 3
	for deal := 1; deal <= completedDeals; deal++ {
		game.Deal = deal
		if err := game.finishDeal(DealEndAllTricksPlayed); err != nil {
			t.Fatal(err)
		}
	}

	if len(game.DealHistory) != MaxDealHistoryLength {
		t.Fatalf("history length = %d, want %d", len(game.DealHistory), MaxDealHistoryLength)
	}
	wantFirst := completedDeals - MaxDealHistoryLength + 1
	if game.DealHistory[0].Deal != wantFirst ||
		game.DealHistory[len(game.DealHistory)-1].Deal != completedDeals {
		t.Fatalf("history bounds = %d..%d, want %d..%d",
			game.DealHistory[0].Deal,
			game.DealHistory[len(game.DealHistory)-1].Deal,
			wantFirst,
			completedDeals,
		)
	}
	if game.LastDeal == nil || game.LastDeal.Deal != completedDeals {
		t.Fatalf("last deal = %+v, want deal %d", game.LastDeal, completedDeals)
	}
}

func TestDealHistorySeedsLegacyLastDeal(t *testing.T) {
	game := Game{
		Deal:       2,
		PoolTarget: 100,
		Contract:   GameContract(6, Spades),
		Declarer:   0,
		Tricks:     [3]int{6, 2, 2},
		LastDeal: &DealSummary{
			Deal:        1,
			Contract:    GameContract(6, Clubs),
			Declarer:    2,
			Description: "All ten tricks were played.",
		},
	}
	if err := game.finishDeal(DealEndAllTricksPlayed); err != nil {
		t.Fatal(err)
	}
	if len(game.DealHistory) != 2 ||
		game.DealHistory[0].Deal != 1 ||
		game.DealHistory[1].Deal != 2 {
		t.Fatalf("seeded history = %+v", game.DealHistory)
	}
}
