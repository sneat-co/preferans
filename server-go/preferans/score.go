// Copyright 2026 Sneat.app

package preferans

import "fmt"

func (g *Game) finishDeal(description string) error {
	if err := g.scoreDeal(); err != nil {
		return err
	}
	g.LastDeal = &DealSummary{
		Deal:        g.Deal,
		Contract:    g.Contract,
		Declarer:    g.Declarer,
		Tricks:      g.Tricks,
		Description: description,
	}
	// A Sochi pool ends only when every player's pool reaches the agreed
	// target. MaxDeals is retained as a compatibility/telemetry value, not a
	// scoring shortcut: settling early would make open pool points disappear
	// from FinalPoints and produce a false monetary result.
	if g.allPoolsClosed() {
		g.Phase = PhaseFinished
		g.Current = -1
		g.CurrentHand = -1
		return nil
	}
	g.Phase = PhaseBetweenDeals
	g.Current = -1
	g.CurrentHand = -1
	return nil
}

func (g *Game) scoreDeal() error {
	switch g.Contract.Kind {
	case ContractAllPass:
		g.AllPassRun++
		price := g.AllPassRun
		if price > 3 {
			price = 3
		}
		for seat, tricks := range g.Tricks {
			if tricks == 0 {
				g.addPool(seat, price)
			} else {
				g.Scores[seat].Mountain += tricks * price
			}
		}
		return nil
	case ContractMisere:
		g.AllPassRun = 0
		tricks := g.Tricks[g.Declarer]
		if tricks == 0 {
			g.addPool(g.Declarer, ContractValue(Misere))
		} else {
			g.Scores[g.Declarer].Mountain += ContractValue(Misere) * tricks
		}
		return nil
	case ContractGame:
		g.AllPassRun = 0
	default:
		return fmt.Errorf("%w: cannot score contract %+v", ErrInvalidState, g.Contract)
	}

	value := ContractValue(g.Contract)
	if g.HalfWhister >= 0 {
		g.addPool(g.Declarer, value)
		g.Scores[g.HalfWhister].Whists[g.Declarer] += value * (DefenderTarget(g.Contract) / 2)
		return nil
	}
	declarerTricks := g.Tricks[g.Declarer]
	if declarerTricks >= g.Contract.Level {
		g.addPool(g.Declarer, value)
	} else {
		under := g.Contract.Level - declarerTricks
		g.Scores[g.Declarer].Mountain += value * under
		for _, defender := range g.defenders() {
			g.Scores[defender].Whists[g.Declarer] += value * under
		}
	}

	defenders := g.defenders()
	switch g.whistCount() {
	case 1:
		whister := defenders[0]
		if g.Whists[whister] != WhistPlay {
			whister = defenders[1]
		}
		defenderTricks := g.Tricks[defenders[0]] + g.Tricks[defenders[1]]
		g.Scores[whister].Whists[g.Declarer] += value * defenderTricks
		target := DefenderTarget(g.Contract)
		if defenderTricks < target {
			g.Scores[whister].Mountain += value * (target - defenderTricks)
		}
	case 2:
		target := DefenderTarget(g.Contract)
		quotas := [2]int{target / 2, target - target/2}
		for i, defender := range defenders {
			g.Scores[defender].Whists[g.Declarer] += value * g.Tricks[defender]
			if g.Tricks[defender] < quotas[i] {
				g.Scores[defender].Mountain += value * (quotas[i] - g.Tricks[defender])
			}
		}
	}
	return nil
}

// addPool applies the Sochi pool cap and American-aid overflow rule.
func (g *Game) addPool(seat, amount int) {
	if amount <= 0 {
		return
	}
	room := g.PoolTarget - g.Scores[seat].Pool
	if room > amount {
		room = amount
	}
	if room > 0 {
		g.Scores[seat].Pool += room
		amount -= room
	}
	for amount > 0 {
		recipient := -1
		for candidate := 0; candidate < PlayerCount; candidate++ {
			if candidate == seat || g.Scores[candidate].Pool >= g.PoolTarget {
				continue
			}
			if recipient < 0 || g.Scores[candidate].Pool > g.Scores[recipient].Pool {
				recipient = candidate
			}
		}
		if recipient < 0 {
			// With every pool closed, surplus pool points cancel mountain.
			g.Scores[seat].Mountain -= amount
			return
		}
		transfer := g.PoolTarget - g.Scores[recipient].Pool
		if transfer > amount {
			transfer = amount
		}
		g.Scores[recipient].Pool += transfer
		g.Scores[seat].Whists[recipient] += transfer * 10
		amount -= transfer
	}
}

func (g Game) allPoolsClosed() bool {
	for _, score := range g.Scores {
		if score.Pool < g.PoolTarget {
			return false
		}
	}
	return true
}

// FinalPoints returns a zero-sum whist-point result.
func (g Game) FinalPoints() [3]int {
	var raw [3]int
	total := 0
	for seat := 0; seat < PlayerCount; seat++ {
		value := -10 * g.Scores[seat].Mountain
		for other := 0; other < PlayerCount; other++ {
			value += g.Scores[seat].Whists[other]
			value -= g.Scores[other].Whists[seat]
		}
		raw[seat] = value
		total += value
	}
	average := total / PlayerCount
	var points [3]int
	sum := 0
	for seat := range raw {
		points[seat] = raw[seat] - average
		sum += points[seat]
	}
	for seat := 0; sum > 0; seat = (seat + 1) % PlayerCount {
		points[seat]--
		sum--
	}
	for seat := 0; sum < 0; seat = (seat + 1) % PlayerCount {
		points[seat]++
		sum++
	}
	return points
}

// PointsToCoins converts points at the agreed rate while preserving zero sum.
func PointsToCoins(points [3]int, pointsPerCoin int) [3]int {
	if pointsPerCoin <= 0 {
		pointsPerCoin = 10
	}
	var coins [3]int
	sum := 0
	for seat, value := range points {
		coins[seat] = value / pointsPerCoin
		sum += coins[seat]
	}
	for sum > 0 {
		best := 0
		for seat := 1; seat < PlayerCount; seat++ {
			if coins[seat] > coins[best] {
				best = seat
			}
		}
		coins[best]--
		sum--
	}
	for sum < 0 {
		best := 0
		for seat := 1; seat < PlayerCount; seat++ {
			if coins[seat] < coins[best] {
				best = seat
			}
		}
		coins[best]++
		sum++
	}
	return coins
}

// PointsToCappedCoins converts the final zero-sum result to coin deltas while
// capping every player's loss at the equal stake reserved before the game.
func PointsToCappedCoins(points [3]int, pointsPerCoin, stakeCoins int) [3]int {
	coins := PointsToCoins(points, pointsPerCoin)
	if stakeCoins <= 0 {
		return [3]int{}
	}
	largestLoss := 0
	for _, value := range coins {
		if -value > largestLoss {
			largestLoss = -value
		}
	}
	if largestLoss <= stakeCoins {
		return coins
	}
	var capped [3]int
	sum := 0
	for seat, value := range coins {
		capped[seat] = value * stakeCoins / largestLoss
		sum += capped[seat]
	}
	for sum > 0 {
		seat := largestCoinPosition(capped)
		capped[seat]--
		sum--
	}
	for sum < 0 {
		seat := smallestCoinPosition(capped)
		capped[seat]++
		sum++
	}
	return capped
}

func largestCoinPosition(coins [3]int) int {
	best := 0
	for seat := 1; seat < PlayerCount; seat++ {
		if coins[seat] > coins[best] {
			best = seat
		}
	}
	return best
}

func smallestCoinPosition(coins [3]int) int {
	best := 0
	for seat := 1; seat < PlayerCount; seat++ {
		if coins[seat] < coins[best] {
			best = seat
		}
	}
	return best
}
