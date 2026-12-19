---
format: https://specscore.org/features-index-specification
---

# Features

Feature specifications for the Preferans engine and application facade.

## Index

| Feature | Status | Description |
|---------|--------|-------------|
| [Preferans Rules](preferans-rules/README.md) | Stable | Sneat.Games provides an authoritative three-player Sochi Preferans game whose rules do not depend on Telegram, a human client, or an AI model. The engine owns every legal transition and score; the facade adds fair Sneat coin stakes, validated robots, timers, and recoverable lifecycle boundaries. |

## Feature Summaries

### Preferans rules

Defines the authoritative three-player Sochi profile. It covers dealing,
auction, card play, whisting, scoring, the final zero-sum result, Sneat coin
reservation and settlement, robot validation, timers, and inactivity expiry.

## Dependency Graph

```mermaid
graph TD
    R["Preferans rules"]
```

## Open Questions

None at this time.

---
*This document follows the https://specscore.org/features-index-specification*
