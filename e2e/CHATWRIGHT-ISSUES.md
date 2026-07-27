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
| CW-PREF-006 | Production hotfixed; runtime parity validated | The Go Bot API framework accepted any non-empty `date_time_format`, including `"relative"`, and its serialization test used that invalid value. Chatwright's Go and TypeScript Telegram emulators also accepted it because they projected rich text without recursively validating Telegram's wire contract. Production Telegram rejected the same request. | Preferans unit and E2E tests passed while Telegram refused to deliver lobby and table cards containing the expiry or move deadline, blocking the single-card game flow. | SneatBot now emits Telegram's `"r"` relative-time code. Both Chatwright runtimes recursively validate rich text for `sendRichMessage`, `sendRichMessageDraft`, and rich `editMessageText`, including required-field presence and zero values. See the retrospective and prevention checklist below. |
| CW-PREF-007 | Fixed locally in both runtimes and E2E-verified | Chatwright could process a Bot API method returned in a webhook response, but it could not submit Telegram's chat-independent `inline_query` update or retain and inspect an `answerInlineQuery` result. Switch-inline-query buttons were flattened into inert label-only actions. | The new native chosen-chat invitation flow could not prove that the same lobby card stayed in place, or verify the photo, caption, current roster/settings, absence of a raw link, and single Join deep-link button. | Runtime-go and runtime-ts now deliver correlated inline queries, validate and retain JSON/form inline answers, normalize photo/thumbnail URLs, captions and result keyboards, and expose scenario-facing inline-answer expectations. Switch-inline-query buttons retain their prefilled query. `sendPhoto` remains honestly unsupported because an inline photo result is answer data, not a bot-sent chat message. Go race/vet gates and all 200 TypeScript tests pass. The live Preferans journey now verifies the unchanged lobby card, inline photo invitation, roster/settings caption, no exposed deep-link text, and one Join button before a second user joins the table. |
| CW-PREF-008 | Fixed locally in both runtimes and E2E-verified | Chatwright user identity omitted Telegram's optional `language_code` field. | Every emulated user appeared to SneatBot without a Telegram locale, so Russian onboarding and persisted per-player localization could not be exercised end to end. | Runtime-go and runtime-ts now carry an optional language code through their public user/session and platform identities and emit it as `from.language_code` on message, callback-query, and inline-query updates. Mirrored emulator/codec and public chat API tests cover all three update types. The live Preferans suite starts `/pref` as a Russian Telegram user, navigates setup in place, starts a three-seat game, reaches a real bidding decision, and rejects core English UI leakage. |

Do not mark an item resolved until both runtimes pass the same conformance
fixture and this Preferans suite exercises the capability.

## CW-PREF-006 retrospective: production rejected a green build

Telegram's `RichTextDateTime` wire contract is more precise than its
human-readable format names:

- `date_time_format` is required, but an explicitly present empty string is
  valid; otherwise it must match `r|w?[dD]?[tT]?`. Relative time is `"r"`, not
  `"relative"`.
- `unix_time` is required and integer zero is valid.
- Required zero values must remain present on the wire. A plain Go value with
  `omitempty` cannot distinguish “missing” from an explicitly supplied `""` or
  `0`.

The incident crossed three validation layers. The framework validator checked
only that the format was non-empty, a framework JSON round-trip test
accidentally made `"relative"` look canonical, and both Chatwright runtimes
flattened nested rich text without validating it. Consequently the renderer's
own `Validate()` call and the full emulator-backed journey were green, but the
real Bot API returned:

`Bad Request: can't parse InputRichBlock: Invalid date-time format specified`

The production renderer was corrected to emit `"r"`. Runtime-go and runtime-ts
now apply equivalent recursive validation to block text, summaries, captions,
credits, table cells, list items, and nested blocks. Their mirrored conformance
cases accept `"r"` and an explicitly present `date_time_format: ""` with
`unix_time: 0`; they reject `"relative"`, a missing format, and a missing Unix
time before adding anything to the message journal.

### Live non-deliverable A/B probe

The grammar was isolated without messaging a user. Two requests used the same
bot token, rich-message payload, and intentionally non-deliverable bot target;
only `date_time_format` changed:

- `"relative"` failed at parsing with HTTP/API 400:
  `Bad Request: can't parse InputRichBlock: Invalid date-time format specified`.
- `"r"` passed rich parsing and reached delivery, where the deliberately
  impossible target produced HTTP/API 403:
  `Forbidden: the bot can't send messages to the bot`.

Advancing from parser rejection to the expected delivery rejection proves the
format change was causal while keeping the probe non-deliverable.

### Prevention checklist

- Derive compact wire grammars, requiredness, and zero-value semantics from the
  official Bot API contract; do not infer wire values from display names.
- Use presence-aware wire types for required fields whose valid values include
  `""`, `0`, or `false`; audit `omitempty` before release.
- Keep equivalent Go and TypeScript conformance cases for valid boundary
  values, missing required fields, wrong types, and plausible-but-invalid
  human-readable values.
- Traverse every recursive `RichText` location, and exercise
  `sendRichMessage`, `sendRichMessageDraft`, and rich `editMessageText`.
- Assert invalid emulator calls return Telegram-shaped errors and never enter
  the journal.
- Before deploying a newly added Bot API shape, run a non-deliverable live A/B
  probe in addition to framework unit tests and Chatwright E2E.

Focused validation:

- runtime-go:
  `go test -race ./telegram -run TestHandleSendRichMessage_DateTimeFormatConformance`
  and `go vet ./telegram`
- runtime-ts:
  `npm test -- src/telegram/codec.test.ts` and `npm run typecheck`
- SneatBot renderer:
  `go test ./extensions/preferans/bot/cmds4preferansbot -run 'TestRender(Lobby|Table)_UsesNative'`
- all touched repositories: `git diff --check`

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
