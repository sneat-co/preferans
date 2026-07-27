# Preferans black-box E2E

These scenarios are owned by the private Preferans repository, but the system
under test is a real Sneat-Go server process. Chatwright emulates Telegram's
webhook and Bot API HTTP boundaries; the bot, profile router, DAL, wallet,
Invitus adapter, delayed workers, and game facade are the real application
composition.

## Telegram inline-feedback prerequisite

The production bot must have inline feedback enabled in `@BotFather`:

1. Run `/setinlinefeedback`.
2. Select `@SneatBot`.
3. Set feedback to `100%`.

Telegram sends `chosen_inline_result` (including the opaque
`inline_message_id`) only when inline feedback is enabled. Preferans stores
that identifier against the invite/game and uses it to remove **Join** from an
already-posted invitation when the table fills, starts, is cancelled, or
expires. No destination chat ID is supplied or required.

When feedback is disabled or Telegram omits `inline_message_id`, sharing and
joining still work: the handler safely records nothing, newly opened inline
results use fresh table state, and the server rejects joins to a full or
inactive table. The already-posted invitation cannot be edited automatically
without Telegram's opaque identifier.

Run from this directory:

```sh
go test -v ./...
```

The harness defaults to the developer checkout layout below and fails clearly
if a required source repository is absent:

- `~/projects/sneat-co/preferans`
- `~/projects/sneat-co/sneat-go`
- `~/projects/sneat-co/sneat-bots`
- `~/projects/bots-go-framework/*`

Override the Sneat-Go checkout with `SNEAT_GO_DIR`, or provide a prebuilt
workspace through `PREFERANS_E2E_GOWORK`. No production Telegram token,
Firestore project, Firebase identity provider, or AI key is used.

See [CHATWRIGHT-ISSUES.md](CHATWRIGHT-ISSUES.md) for emulator/runtime gaps
found while dogfooding and their upstream resolution status.

See [LESSONS_LEARNED.md](LESSONS_LEARNED.md) for release and test-design rules
learned while taking the same flow from unit tests to the real Telegram wire
contract.
