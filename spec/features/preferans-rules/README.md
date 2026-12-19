---
format: https://specscore.org/feature-specification
status: Stable
---

# Feature: Preferans Rules

> [SpecsCore.**Studio**](https://specscore.studio): | [Explore](https://specscore.studio/app/github.com/sneat-co/preferans/spec/features/preferans-rules?op=explore) | [Edit](https://specscore.studio/app/github.com/sneat-co/preferans/spec/features/preferans-rules?op=edit) | [Ask question](https://specscore.studio/app/github.com/sneat-co/preferans/spec/features/preferans-rules?op=ask) | [Request change](https://specscore.studio/app/github.com/sneat-co/preferans/spec/features/preferans-rules?op=request-change) |

**Status:** Stable
**Source Ideas:** —

## Summary

Sneat.Games provides an authoritative three-player Sochi Preferans game whose
rules do not depend on Telegram, a human client, or an AI model. The engine
owns every legal transition and score; the facade adds fair Sneat coin stakes,
validated robots, timers, and recoverable lifecycle boundaries.

## Problem

Preferans has several regional conventions and a non-trivial score sheet.
Without an explicit profile, superficially reasonable implementations can
disagree about bidding, whist liability, all-pass progression, pool closure,
or the value converted to coins. Client-side and language-model decisions are
also untrusted, while interrupted wallet or timer work must not duplicate a
move or debit.

This feature is the canonical contract for the variant implemented by this
repository. Host applications such as SneatBot consume it; they do not redefine
the game.

## Design Principles

- The engine is the sole authority for legal actions and scores.
- Hidden information is viewer-specific and never exposed for convenience.
- The rules profile is explicit: three-player Sochi, responsible and boorish
  whist, progressive all-pass, and no optional Stalingrad convention.
- A game result is zero-sum before it is converted to coins.
- Wallet effects occur at game boundaries, never on individual turns.
- Every external side effect is retryable and idempotent.

## Behavior

### Table, deck, and deal

#### REQ: three-player-table

A table MUST contain exactly three seats. Each seat is occupied by an invited
human, a random robot, or a Claude Haiku, Sonnet, or Opus robot before the game
can start.

#### REQ: deck-and-ranks

The game MUST use one 32-card deck containing 7, 8, 9, 10, J, Q, K, and A in
each of ♠, ♣, ♦, and ♥. Rank order MUST be 7 low through A high.

#### REQ: deal-shape

The dealer MUST give each player ten cards in two-card packets and place two
cards in the pickup. The dealer and forehand MUST rotate clockwise between
deals; forehand is the seat after the dealer.

#### REQ: information-boundary

A player's hand MUST be visible only to that player unless the rules explicitly
open it. The pickup becomes public when the auction winner takes it. Discards
remain hidden. Legal actions MUST be calculated for the acting seat and MUST
not reveal another player's private cards.

### Auction and declaration

#### REQ: contract-order

Normal contracts MUST rank in this order:

`6♠, 6♣, 6♦, 6♥, 6NT, 7♠ … 8NT, Misère, 9♠ … 10NT`.

Normal contract values MUST be 2, 4, 6, 8, and 10 for levels 6 through 10.
Misère MUST have value 10.

#### REQ: stepwise-auction

The auction's first normal call MUST be only the current progressive floor:
6♠ normally, 7♠ after one consecutive all-pass deal, or 8♠ after two or more;
forehand acts first and MAY pass.
After a standing call, the next normal game MUST advance exactly one normal
contract in rank order; Misère is skipped when advancing the normal-game
ladder. Forehand MAY instead hold an opponent's current normal bid at the same
rank. Any active player MAY bid Misère when eligible or pass. Jump bids MUST
NOT be legal. Misère MUST NOT be held at equal rank.

#### REQ: pass-is-final

A player who passes MUST take no further part in that deal's auction. The
auction ends when two players have passed after at least one bid. The remaining
highest bidder becomes declarer.

#### REQ: cabal-misere

Misère MUST be legal only as a player's first non-pass call. A player who has
made a normal bid MUST NOT later bid or declare Misère. A player who bid
Misère MUST play Misère and MUST NOT convert it to a normal contract.

#### REQ: all-pass

If all three players pass without a bid, the deal MUST become all-pass
(raspasovka). After one consecutive all-pass deal the next normal opening
level MUST be at least 7; after two or more it MUST be at least 8.

#### REQ: pickup-discard-declare

The auction winner MUST reveal and add both pickup cards, discard exactly two
cards face down, and—unless the bid was Misère—declare a normal contract at
least as high as the auction result. The declared strain may differ from the
auction strain.

### Trick play

#### REQ: first-lead

Forehand MUST lead the first trick of every normal or Misère deal. The winner
of each completed trick MUST lead the next, except for the first three
all-pass tricks described below.

#### REQ: follow-and-trump

An acting hand MUST follow the led suit when possible. If void in the led suit
during a trump contract, it MUST play trump when possible. If neither is
possible, any card is legal. No-trump, Misère, and ordinary all-pass play have
no trump suit.

#### REQ: trick-winner

The highest trump MUST win a trick containing trump. Otherwise, the highest
card of the required or led suit MUST win. Cards of unrelated suits MUST NOT
win.

#### REQ: all-pass-play

For all-pass, the first pickup card MUST determine the required suit for trick
one and the second pickup card for trick two; the pickup rank is irrelevant.
Forehand MUST lead each of the first three tricks. From trick four onward, the
previous trick winner leads and ordinary no-trump follow-suit rules apply.

### Misère and defense

#### REQ: misere-play

Misère MUST be played without trump and without a whist auction. Both defender
hands MUST be open to all players. When the Misère declarer is forehand, those
hands MUST remain closed until immediately after the declarer's first lead;
otherwise they MUST open before trick play begins. Declarer succeeds only by
taking zero tricks.

#### REQ: whist-decisions

After a normal declaration, defenders decide in clockwise order whether to
Whist or Pass. Required defender totals MUST be four tricks against level 6,
two against level 7, and one against levels 8, 9, and 10. A level-10 contract
MUST be played even when both defenders pass; lower contracts MAY finish
without card play when both pass.

#### REQ: half-whist

Half-whist MUST be available only on level 6 or 7 when the first defender has
passed. If the second defender offers half-whist, the first defender gets one
explicit choice: accept the half-whist settlement or whist instead. Acceptance
MUST finish the deal without card play, award the declarer a made contract, and
award only the half-whister the whists for half the defender target.

#### REQ: open-or-closed-whist

When exactly one defender whists, that whister MUST choose open or closed play.
In open play both defender hands are visible and the sole whister controls
both. In closed play each defender controls and sees only their own hand. When
both defenders whist, play MUST be closed.

### Sochi scoring

#### REQ: declarer-score

For a made normal contract, declarer MUST receive the contract value in pool.
For each undertrick, declarer MUST receive the contract value in mountain and
each defender MUST receive the same undertrick amount in whists against
declarer. For Misère, zero tricks awards 10 pool; every trick taken adds 10
mountain and creates no defender whists.

#### REQ: defender-score

Each whisting side MUST receive the contract value in whists for every
defender trick. A sole whister owns the combined tricks of both defenders and
alone carries any shortfall against the full defender target. With two
whisters, the target is divided fairly; when the target is one, the second
defender carries that obligation. This profile uses responsible whist
penalties and boorish allocation rather than gentlemanly sharing.

#### REQ: all-pass-score

Consecutive all-pass deals MUST have prices 1, 2, then 3 for the third and
later deal. A player with zero tricks receives that price in pool; otherwise
each trick adds that price to the player's mountain. A non-all-pass contract
resets the progression.

#### REQ: pool-cap-and-aid

Pool points MUST be capped at the configured target. Surplus MUST be transferred
as American aid to the incomplete opponent currently closest to the target,
creating ten whists per transferred pool point from the recipient to the
helper. If every pool is closed, surplus cancels the earner's mountain.

#### REQ: game-end

The game MUST end only when every player's pool reaches the configured target.
A deal-count value MAY be retained for compatibility or telemetry but MUST NOT
truncate an unfinished pool.

#### REQ: final-points

After all pools close, each player's raw result MUST equal outgoing whists
minus incoming whists minus ten times mountain. Results MUST be normalized to
an integer zero-sum vector without changing their relative economic meaning.

### Stakes and wallet boundaries

#### REQ: public-stake-offers

Each player MUST publicly offer a maximum Sneat coin stake before readiness.
When all three seats are ready, the table stake MUST be the minimum offer.
Robots MUST have a visible house-backed offer and MUST NOT debit a user wallet.

#### REQ: reserve-once

The agreed stake MUST be reserved once from each human at game start with an
idempotency key. No turn, bid, trick, deal, or score update may touch a wallet.
The game MUST NOT start until every required human reservation is durably
recorded.

#### REQ: capped-zero-sum-coins

Final whist points MUST be divided by the pre-agreed points-per-coin rate. Coin
deltas MUST remain zero-sum after integer rounding. If any computed human loss
would exceed the equal reserved stake, every delta MUST be scaled so the
largest human loss equals the stake and zero-sum is preserved. Robot gains and
losses are house-backed: a robot loss MUST NOT trigger stake scaling or reduce
otherwise valid human winnings.

#### REQ: settle-or-refund-once

A normally finished game MUST resolve each human wallet once, returning the
stake plus that player's coin delta. A cancelled or expired game MUST refund
each attempted or completed human reservation once. Partial failures MUST be
safe to retry without duplicate debits or awards.

### Robots, timers, and lifecycle

#### REQ: authoritative-actions

Every human, random-robot, AI, and timeout action MUST be accepted only if it
is present in the engine's current legal-action set. Replayed, out-of-turn,
invented-card, hidden-card, and illegal follow-suit actions MUST be rejected.

#### REQ: random-robot

A random robot MUST uniformly choose from the current legal actions supplied by
the engine. It MUST NOT construct an action independently.

#### REQ: ai-validation

Haiku, Sonnet, and Opus robots MUST receive the acting hand, legally visible
open hands, current auction history with player names and actions, the last
completed trick, the current trick, a bounded set of recent completed-deal
summaries, public scores, and exact legal action IDs. The prompt MUST NOT expose
another player's closed hand or any discard. An AI gets at most three attempts.
After an invalid response, the next request MUST include the validation reason
and current legal IDs. After three invalid or failed attempts, the service MUST
choose a legal random fallback and expose a structured, localized warning
without stopping the game.

#### REQ: optional-turn-timer

The timer MUST be disabled unless configured before play. When enabled, an
expired human turn MUST apply one current legal action using the configured
random or conservative-worst strategy. Delivery MUST be bound to a durable
turn nonce, deadline, deal, phase, acting seat, and acting hand so stale or
duplicate tasks are no-ops.

#### REQ: inactivity-expiry

Every started unfinished game MUST have a separate seven-day inactivity lease,
including when turn timers are disabled. Only successful game progress may
refresh it; presentation-only updates MUST NOT. Expiry MUST suppress further
actions, mark the game as inactive, and run the idempotent human-stake refund.

#### REQ: durable-history

The engine MUST persist the latest completed deal and a bounded history of the
12 most recent deals, including contract, declarer, tricks, and a structured
completion reason. Player-facing layers MUST localize the structured data and
MUST NOT persist UI prose as game truth.

## Interaction with Other Features

Telegram rendering, inline invitations, command registration, loyalty awards,
and language-specific copy belong to SneatBot. They consume viewer-specific
state and legal actions from this feature but MUST NOT create alternate rules.
Sneat Invitus owns invitation records and Sneat wallets own coin ledgers; this
facade coordinates them through injected ports.

## Verification Sources

| Concern | Implementation | Primary verification |
|---|---|---|
| Auction, contracts, and play | `server-go/preferans/{contract,legal,apply}.go` | `server-go/preferans/engine_test.go` |
| Sochi scoring and pool closure | `server-go/preferans/score.go` | `server-go/preferans/engine_test.go`, `deal_summary_test.go` |
| Human-liability stake conversion | `server-go/preferans/score.go`, `server-go/facade4preferans/robots.go` | `TestPointsToCappedCoinsForLiableSeats*`, `TestFinishedGameDoesNotCapHouseBackedRobotLoss` |
| Viewer secrecy and structured state | `server-go/facade4preferans/view.go` | `view_visibility_test.go`, `structured_notices_test.go` |
| Reservation, settlement, and refund | `server-go/facade4preferans/{stakes,robots,lifecycle}.go` | `economy_saga_test.go`, `active_game_expiry_test.go` |
| AI context, secrecy, retries, and fallback | `server-go/facade4preferans/{view,robots}.go` | `view_visibility_test.go`, `service_test.go`, `view_warning_test.go` |
| AWOL and race safety | `server-go/facade4preferans/timer.go` | `timer_strategy_test.go`, `timer_race_test.go` |
| Telegram journeys | `e2e/preferans_e2e_test.go` | Chatwright runtime against SneatGo |

Reference descriptions of the selected rules profile:
[Sochi scoring and progression](https://preferans.games/sochi/rules/) and
[three-player Russian Preferans rules](https://brisbanecards.org/wp-content/uploads/2025/03/russian-preferans-rules-3.pdf).
This document remains normative where external descriptions present optional
conventions.

## Acceptance Criteria

### AC: complete-legal-game

**Requirements:** preferans-rules#req:three-player-table, preferans-rules#req:deck-and-ranks, preferans-rules#req:deal-shape, preferans-rules#req:contract-order, preferans-rules#req:stepwise-auction, preferans-rules#req:pass-is-final, preferans-rules#req:pickup-discard-declare, preferans-rules#req:first-lead, preferans-rules#req:follow-and-trump, preferans-rules#req:trick-winner

Every deal can progress from a valid shuffled deck through the appropriate
auction, declaration, and ten legal tricks without accepting an action outside
the authoritative legal-action set.

### AC: special-contracts

**Requirements:** preferans-rules#req:cabal-misere, preferans-rules#req:all-pass, preferans-rules#req:all-pass-play, preferans-rules#req:misere-play, preferans-rules#req:whist-decisions, preferans-rules#req:half-whist, preferans-rules#req:open-or-closed-whist

Misère, all-pass, pass/pass, half-whist, single-whist, double-whist, and
level-10 defense each enter the specified play or early-settlement path with
the correct visibility and controller.

### AC: score-and-settle

**Requirements:** preferans-rules#req:declarer-score, preferans-rules#req:defender-score, preferans-rules#req:all-pass-score, preferans-rules#req:pool-cap-and-aid, preferans-rules#req:game-end, preferans-rules#req:final-points, preferans-rules#req:public-stake-offers, preferans-rules#req:reserve-once, preferans-rules#req:capped-zero-sum-coins, preferans-rules#req:settle-or-refund-once

Every completed pool produces a reproducible zero-sum whist result and a
stake-capped zero-sum coin result; wallet effects occur only through idempotent
start reservation and final settlement or refund boundaries.

### AC: untrusted-and-asynchronous-actors

**Requirements:** preferans-rules#req:information-boundary, preferans-rules#req:authoritative-actions, preferans-rules#req:random-robot, preferans-rules#req:ai-validation, preferans-rules#req:optional-turn-timer, preferans-rules#req:inactivity-expiry, preferans-rules#req:durable-history

Human clients, AI output, random robots, retries, stale timer deliveries, and
presentation refreshes cannot expose hidden information, create an illegal
move, duplicate a move or wallet effect, or keep an abandoned reserved-stake
game active indefinitely.

## Open Questions

None at this time.

---
*This document follows the https://specscore.org/feature-specification*
