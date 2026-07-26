// Copyright 2026 Sneat.app

package facade4preferans

import (
	"strings"
	"testing"
)

func TestEconomyWarningDoesNotExposeInternalErrors(t *testing.T) {
	const internalError = "rpc error: code = InvalidArgument desc = Property Engine contains an invalid nested entity"
	record := GameRecord{
		ReservationStatus: ReservationReserved,
		ReservationError:  "reserved; automatic start pending: " + internalError,
		SettlementError:   "database password and stack trace",
	}

	warning := economyWarningFor(record, effectiveReservationStatus(record))
	for _, secret := range []string{
		"rpc error",
		"InvalidArgument",
		"Property Engine",
		"database password",
		"stack trace",
	} {
		if strings.Contains(warning, secret) {
			t.Fatalf("warning %q exposes %q", warning, secret)
		}
	}
	const want = "Stakes are reserved, but the game has not started yet. The host can retry or cancel for a refund. " +
		"The result is saved, but coin payouts are still being processed. It is safe to retry."
	if warning != want {
		t.Fatalf("warning = %q, want %q", warning, want)
	}
}

func TestEconomyWarningIsStatusAware(t *testing.T) {
	tests := []struct {
		name   string
		record GameRecord
		want   string
	}{
		{
			name: "reserving",
			record: GameRecord{
				ReservationStatus: ReservationReserving,
				ReservationError:  "internal",
			},
			want: "Stake setup needs attention. It is safe to retry; completed reservations stay protected.",
		},
		{
			name: "refunding",
			record: GameRecord{
				ReservationStatus: ReservationRefunding,
				ReservationError:  "internal",
			},
			want: "Coin refunds are still being processed. It is safe to retry.",
		},
		{
			name: "started",
			record: GameRecord{
				Started:           true,
				ReservationStatus: ReservationReserved,
				ReservationError:  "internal",
			},
			want: "Stakes are reserved. A background game task is delayed; it is safe to retry.",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := economyWarningFor(test.record, effectiveReservationStatus(test.record))
			if got != test.want {
				t.Fatalf("warning = %q, want %q", got, test.want)
			}
		})
	}
}
