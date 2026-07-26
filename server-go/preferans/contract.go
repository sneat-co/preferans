// Copyright 2026 Sneat.app

package preferans

import (
	"fmt"
	"strconv"
)

type ContractKind string

const (
	ContractGame    ContractKind = "game"
	ContractMisere  ContractKind = "misere"
	ContractAllPass ContractKind = "all_pass"
)

type Contract struct {
	Kind   ContractKind `json:"kind"`
	Level  int          `json:"level,omitempty"`
	Strain Suit         `json:"strain,omitempty"`
}

var Misere = Contract{Kind: ContractMisere}
var AllPass = Contract{Kind: ContractAllPass}

func GameContract(level int, strain Suit) Contract {
	return Contract{Kind: ContractGame, Level: level, Strain: strain}
}

func (c Contract) Valid() bool {
	switch c.Kind {
	case ContractMisere, ContractAllPass:
		return c.Level == 0
	case ContractGame:
		return c.Level >= 6 && c.Level <= 10 && c.Strain.Valid()
	default:
		return false
	}
}

func (c Contract) Code() string {
	switch c.Kind {
	case ContractMisere:
		return "m"
	case ContractAllPass:
		return "ap"
	case ContractGame:
		return strconv.Itoa(c.Level) + string(c.Strain.code())
	default:
		return "?"
	}
}

func ParseContract(v string) (Contract, error) {
	switch v {
	case "m":
		return Misere, nil
	case "ap":
		return AllPass, nil
	}
	if len(v) < 2 || len(v) > 3 {
		return Contract{}, fmt.Errorf("invalid contract %q", v)
	}
	level, err := strconv.Atoi(v[:len(v)-1])
	if err != nil {
		return Contract{}, fmt.Errorf("invalid contract %q", v)
	}
	strain, ok := suitFromCode(v[len(v)-1])
	c := GameContract(level, strain)
	if !ok || !c.Valid() {
		return Contract{}, fmt.Errorf("invalid contract %q", v)
	}
	return c, nil
}

func (c Contract) Label() string {
	switch c.Kind {
	case ContractMisere:
		return "Misère"
	case ContractAllPass:
		return "All-pass"
	case ContractGame:
		return fmt.Sprintf("%d%s", c.Level, c.Strain.Symbol())
	default:
		return "Unknown"
	}
}

// Rank orders legal auction calls. Misère sits between 8NT and 9♠.
func (c Contract) Rank() int {
	if c.Kind == ContractMisere {
		return 15
	}
	if c.Kind != ContractGame || !c.Valid() {
		return -1
	}
	base := (c.Level - 6) * 5
	if c.Level >= 9 {
		base++ // leave rank 15 for misère
	}
	return base + int(c.Strain)
}

func ContractByRank(rank int) (Contract, bool) {
	if rank == 15 {
		return Misere, true
	}
	if rank < 0 || rank > 25 {
		return Contract{}, false
	}
	if rank > 15 {
		rank--
	}
	level := 6 + rank/5
	strain := Suit(rank % 5)
	c := GameContract(level, strain)
	return c, c.Valid()
}

func NextContract(c Contract) (Contract, bool) {
	rank := c.Rank()
	if rank < 0 {
		return GameContract(6, Spades), true
	}
	return ContractByRank(rank + 1)
}

func ContractValue(c Contract) int {
	if c.Kind == ContractMisere {
		return 10
	}
	if c.Kind != ContractGame {
		return 0
	}
	return (c.Level - 5) * 2
}

func DefenderTarget(c Contract) int {
	if c.Kind != ContractGame {
		return 0
	}
	switch c.Level {
	case 6:
		return 4
	case 7:
		return 2
	case 8, 9:
		return 1
	case 10:
		// A ten-level game is checked even when both defenders pass.
		return 1
	default:
		return 0
	}
}
