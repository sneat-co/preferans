// Copyright 2026 Sneat.app

package preferans

import (
	"fmt"
	"sort"
	"strings"
)

// Suit order is also the contract-auction order.
type Suit uint8

const (
	Spades Suit = iota
	Clubs
	Diamonds
	Hearts
	NoTrump
)

func (s Suit) Valid() bool { return s <= NoTrump }

func (s Suit) Symbol() string {
	switch s {
	case Spades:
		return "♠️"
	case Clubs:
		return "♣️"
	case Diamonds:
		return "♦️"
	case Hearts:
		return "♥️"
	case NoTrump:
		return "NT"
	default:
		return "?"
	}
}

func (s Suit) code() byte {
	switch s {
	case Spades:
		return 's'
	case Clubs:
		return 'c'
	case Diamonds:
		return 'd'
	case Hearts:
		return 'h'
	default:
		return 'n'
	}
}

func suitFromCode(v byte) (Suit, bool) {
	switch v {
	case 's':
		return Spades, true
	case 'c':
		return Clubs, true
	case 'd':
		return Diamonds, true
	case 'h':
		return Hearts, true
	case 'n':
		return NoTrump, true
	default:
		return 0, false
	}
}

type Rank uint8

const (
	Seven Rank = 7 + iota
	Eight
	Nine
	Ten
	Jack
	Queen
	King
	Ace
)

func (r Rank) Valid() bool { return r >= Seven && r <= Ace }

func (r Rank) String() string {
	switch r {
	case Seven, Eight, Nine, Ten:
		return fmt.Sprintf("%d", r)
	case Jack:
		return "J"
	case Queen:
		return "Q"
	case King:
		return "K"
	case Ace:
		return "A"
	default:
		return "?"
	}
}

func (r Rank) code() byte {
	switch r {
	case Seven:
		return '7'
	case Eight:
		return '8'
	case Nine:
		return '9'
	case Ten:
		return 'T'
	case Jack:
		return 'J'
	case Queen:
		return 'Q'
	case King:
		return 'K'
	default:
		return 'A'
	}
}

func rankFromCode(v byte) (Rank, bool) {
	switch v {
	case '7':
		return Seven, true
	case '8':
		return Eight, true
	case '9':
		return Nine, true
	case 'T':
		return Ten, true
	case 'J':
		return Jack, true
	case 'Q':
		return Queen, true
	case 'K':
		return King, true
	case 'A':
		return Ace, true
	default:
		return 0, false
	}
}

type Card struct {
	Suit Suit `json:"suit"`
	Rank Rank `json:"rank"`
}

func (c Card) Valid() bool { return c.Suit <= Hearts && c.Rank.Valid() }

// Code is compact and stable for Telegram callback payloads, for example sA.
func (c Card) Code() string {
	if !c.Valid() {
		return "??"
	}
	return string([]byte{c.Suit.code(), c.Rank.code()})
}

func ParseCard(v string) (Card, error) {
	v = strings.TrimSpace(v)
	if len(v) != 2 {
		return Card{}, fmt.Errorf("invalid card code %q", v)
	}
	suit, ok := suitFromCode(v[0])
	if !ok || suit == NoTrump {
		return Card{}, fmt.Errorf("invalid card suit in %q", v)
	}
	rank, ok := rankFromCode(v[1])
	if !ok {
		return Card{}, fmt.Errorf("invalid card rank in %q", v)
	}
	return Card{Suit: suit, Rank: rank}, nil
}

// Emoji renders a compact, readable Telegram card face.
func (c Card) Emoji() string {
	if !c.Valid() {
		return "🂠"
	}
	return c.Rank.String() + c.Suit.Symbol()
}

func Deck() []Card {
	deck := make([]Card, 0, 32)
	for suit := Spades; suit <= Hearts; suit++ {
		for rank := Seven; rank <= Ace; rank++ {
			deck = append(deck, Card{Suit: suit, Rank: rank})
		}
	}
	return deck
}

func SortHand(hand []Card) {
	sort.Slice(hand, func(i, j int) bool {
		if hand[i].Suit != hand[j].Suit {
			return hand[i].Suit < hand[j].Suit
		}
		return hand[i].Rank > hand[j].Rank
	})
}

func HasCard(hand []Card, card Card) bool {
	for _, candidate := range hand {
		if candidate == card {
			return true
		}
	}
	return false
}

func removeCard(hand []Card, card Card) ([]Card, bool) {
	for i, candidate := range hand {
		if candidate == card {
			return append(hand[:i:i], hand[i+1:]...), true
		}
	}
	return hand, false
}
