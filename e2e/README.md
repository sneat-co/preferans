# Preferans black-box E2E

These scenarios are owned by the private Preferans repository, but the system
under test is a real Sneat-Go server process. Chatwright emulates Telegram's
webhook and Bot API HTTP boundaries; the bot, profile router, DAL, wallet,
Invitus adapter, delayed workers, and game facade are the real application
composition.

Run from this directory:

```sh
go test -v ./...
```

The harness defaults to the developer checkout layout below and fails clearly
if a required source repository is absent:

- `~/projects/sneat-games/preferans`
- `~/projects/sneat-co/sneat-go`
- `~/projects/sneat-co/sneat-bots`
- `~/projects/bots-go-framework/*`

Override the Sneat-Go checkout with `SNEAT_GO_DIR`, or provide a prebuilt
workspace through `PREFERANS_E2E_GOWORK`. No production Telegram token,
Firestore project, Firebase identity provider, or AI key is used.

See [CHATWRIGHT-ISSUES.md](CHATWRIGHT-ISSUES.md) for emulator/runtime gaps
found while dogfooding and their upstream resolution status.
