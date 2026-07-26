// Copyright 2026 Sneat.app

package preferans

// IntnSource is the tiny randomness port needed for unbiased shuffling and
// random robot choices.
type IntnSource interface {
	Intn(n int) (int, error)
}

func ShuffledDeck(source IntnSource) ([]Card, error) {
	deck := Deck()
	for i := len(deck) - 1; i > 0; i-- {
		j, err := source.Intn(i + 1)
		if err != nil {
			return nil, err
		}
		deck[i], deck[j] = deck[j], deck[i]
	}
	return deck, nil
}
