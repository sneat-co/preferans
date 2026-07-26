# Chatwright dogfood issue log

Preferans fixes Chatwright gaps upstream rather than hiding them behind product
test workarounds. This log records what was found, the fidelity impact, and the
cross-runtime status.

| ID | Status | Gap | Preferans impact | Required upstream resolution |
|---|---|---|---|---|
| CW-PREF-001 | In progress | Telegram emulation did not capture Bot API 10.2 native rich messages or drafts. The first implementation also decoded requests through the framework's outgoing-only `InputRichBlock`, whose marshal-only `caption` field silently lost table captions. | Native score tables, collapsible rules/history, localized `date_time`, and the final “Confirmed wallet settlement” caption could not all be asserted end to end. | Fixed locally in runtime-go and runtime-ts for `sendRichMessage`, rich `editMessageText`, and `sendRichMessageDraft`, with block-to-accessible-text projection and parity tests. Go now decodes through an emulator-owned wire projection that preserves recursively visible captions; TypeScript projects the same table-caption text. The full Preferans robot journey exercises the native rich send/edit path through final settlement. Remaining before “Resolved”: preserve the native block tree in a versioned neutral format and run both runtimes against one shared conformance fixture. |
| CW-PREF-002 | In progress | Neutral actions exposed label, callback ID, and URL, but not Telegram `copy_text.text`. | The invite Copy button label was visible, but its copied deep link could not be deterministically verified. | Fixed in both live runtimes (`Action.CopyText` / `JournalAction.copyText`) with tests. The Preferans Invitus journey now asserts the copied deep link. Remaining before “Resolved”: the immutable run-bundle v1 SDK cannot be changed; carry this field in a future versioned wire format and its shared fixture. |
| CW-PREF-003 | Fixed and E2E-verified | The high-level scenario API could click only an advertised action; it could not submit a deliberately stale or illegal callback ID to a known message. | The black-box suite could not prove server recovery from forged/stale game moves, even though facade tests covered validation. | Added the explicitly developer-only `Chat.SubmitCallback` (Go) and `Chat.submitCallback` (TypeScript) verbs with exact message targeting and parity tests. Actor-facing click validation remains strict. The Preferans suite now submits a forged callback and verifies recovery on the same game card. |
| CW-PREF-004 | Fixed, cross-runtime, and E2E-verified | The Go emulator discarded a successful webhook response body even when it contained Telegram's inline Bot API method request. TypeScript likewise had no implemented HTTP webhook-response seam, so its codec parity alone could not exercise this Telegram transport behaviour. | SneatBot returned `/games` via the latency-saving inline webhook path, so Chatwright saw a successful webhook but no bot message and the journey stopped at onboarding. | Go now recognises JSON and form-encoded inline method responses and runs them through the same Bot API handlers used by ordinary requests. TypeScript's `HttpTransport` now posts updates to the bot webhook, recognises the same two response encodings, and normalises the inline method to a regular `BotCall`, which `Session` executes through the same codec/journal path as iframe calls. Mirrored transport tests cover both encodings; the real Sneat-Go `/games` journey exercises Go's JSON path. |
| CW-PREF-005 | Fixed locally | Go webhook-delivery failures reported only the HTTP status and discarded the response body. | A host-side 400/500 surfaced as an opaque Chatwright failure, hiding actionable framework or datastore diagnostics during E2E runs. | Delivery errors now include a bounded response-body detail while preserving the status. |

Do not mark an item resolved until both runtimes pass the same conformance
fixture and this Preferans suite exercises the capability.

Validation on 2026-07-26:

- runtime-go: `go test -race ./...`, `go vet ./...`, `git diff --check`
- runtime-ts: `npm test` (193 tests), `npm run typecheck`, `git diff --check`
- runtime-ts inline webhook parity:
  `src/transport/http-transport.test.ts` drives both JSON and form responses
  through `HttpTransport` → `Session` → `TelegramCodec` and asserts the
  resulting journal entries; a third case proves an invalid inline method's
  Telegram-shaped `400` is surfaced as a transport failure
- focused rich-message regression: Go `TestHandleSendRichMessage_ProjectsBlocksAndCopyText`
  and TypeScript `TelegramCodec.handleCall: native rich messages` both assert
  `Confirmed wallet settlement` from the table caption
- Preferans E2E: the real Sneat-Go server first reached a 218-deal final
  settlement, exposing CW-PREF-001's outgoing-type decode bug. On the post-fix
  rerun, both black-box journeys pass from the final release worktrees:
  `/games` onboarding, forged-callback recovery, an exact 15-second AWOL move,
  a full robot game through confirmed wallet settlement, and the
  Invitus/copy-text/public-minimum-stake flow. The run also exposed a separate
  Sneat-Go test-host defect: its generic development delayer compressed
  deadlines while the engine correctly rejected early delivery. Preferans
  workers now use exact wall-clock scheduling in that host.
