# Preferans

Private, host-agnostic Preferans engine and application facade used by Sneat
game clients.

The normative rules and lifecycle contract is the
[SpecScore Preferans Rules feature](spec/features/preferans-rules/README.md).

The initial rules profile is three-player Sochi Preferans:

- 32-card deck, ten cards per player and a two-card talon
- sequential bidding from 6♠ through 10NT, plus cabal misère
- all-pass deals, declarer talon/discard, whist/pass decisions
- authoritative follow-suit and trump validation
- pool, mountain and whist scoring with a configurable pool target
- random robots and Claude Haiku, Sonnet and Opus robots
- optional stale-safe move timers with random or conservative
  liability-minimizing AWOL play
- public per-player stake offers; the minimum is reserved equally when all are ready
- two-boundary Sneat coin settlement: reserve before play, resolve the capped pot at the end
- invitations through an injected Sneat invitus port

The engine never trusts a client or language-model move. Every move is checked
against `LegalActions`; invalid AI output is retried with the validation error
and the exact legal action IDs.

```shell
go test ./...
go vet ./...
```
