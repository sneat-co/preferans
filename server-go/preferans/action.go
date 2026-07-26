// Copyright 2026 Sneat.app

package preferans

import (
	"fmt"
	"strings"
)

type ActionType string

const (
	ActionPass        ActionType = "pass"
	ActionBid         ActionType = "bid"
	ActionDiscard     ActionType = "discard"
	ActionDeclare     ActionType = "declare"
	ActionWhist       ActionType = "whist"
	ActionHalfWhist   ActionType = "half_whist"
	ActionOpenWhist   ActionType = "open_whist"
	ActionClosedWhist ActionType = "closed_whist"
	ActionPlay        ActionType = "play"
)

type Action struct {
	Type     ActionType `json:"type"`
	Contract Contract   `json:"contract,omitempty"`
	Card     Card       `json:"card,omitempty"`
}

func (a Action) ID() string {
	switch a.Type {
	case ActionPass, ActionWhist, ActionHalfWhist, ActionOpenWhist, ActionClosedWhist:
		return string(a.Type)
	case ActionBid, ActionDeclare:
		return string(a.Type) + ":" + a.Contract.Code()
	case ActionDiscard, ActionPlay:
		return string(a.Type) + ":" + a.Card.Code()
	default:
		return "?"
	}
}

func (a Action) Label() string {
	switch a.Type {
	case ActionPass:
		return "Pass"
	case ActionBid:
		return "Bid " + a.Contract.Label()
	case ActionDiscard:
		return "Discard " + a.Card.Emoji()
	case ActionDeclare:
		return "Play " + a.Contract.Label()
	case ActionWhist:
		return "Whist"
	case ActionHalfWhist:
		return "Half-whist"
	case ActionOpenWhist:
		return "Play open"
	case ActionClosedWhist:
		return "Play closed"
	case ActionPlay:
		return a.Card.Emoji()
	default:
		return "Unknown"
	}
}

func ParseActionID(v string) (Action, error) {
	v = strings.TrimSpace(v)
	switch v {
	case string(ActionPass):
		return Action{Type: ActionPass}, nil
	case string(ActionWhist):
		return Action{Type: ActionWhist}, nil
	case string(ActionHalfWhist):
		return Action{Type: ActionHalfWhist}, nil
	case string(ActionOpenWhist):
		return Action{Type: ActionOpenWhist}, nil
	case string(ActionClosedWhist):
		return Action{Type: ActionClosedWhist}, nil
	}
	parts := strings.Split(v, ":")
	if len(parts) != 2 {
		return Action{}, fmt.Errorf("%w: invalid action ID %q", ErrIllegalAction, v)
	}
	switch ActionType(parts[0]) {
	case ActionBid, ActionDeclare:
		contract, err := ParseContract(parts[1])
		if err != nil {
			return Action{}, fmt.Errorf("%w: invalid contract in action %q: %v", ErrIllegalAction, v, err)
		}
		return Action{Type: ActionType(parts[0]), Contract: contract}, nil
	case ActionDiscard, ActionPlay:
		card, err := ParseCard(parts[1])
		if err != nil {
			return Action{}, fmt.Errorf("%w: invalid card in action %q: %v", ErrIllegalAction, v, err)
		}
		return Action{Type: ActionType(parts[0]), Card: card}, nil
	default:
		return Action{}, fmt.Errorf("%w: unknown action type %q", ErrIllegalAction, parts[0])
	}
}
