# Preferans delivery lessons

These are release gates, not suggestions. Each rule came from a failure that
compiled or passed at a lower test layer.

## Build the declared dependency graph

A local `go.work` is excellent for coordinated development, but it can hide an
unreleased or unreferenced dependency. Preferans E2E compiled locally with new
Chatwright APIs while `e2e/go.mod` still declared a version that did not contain
them.

- Run the coordinated workspace tests during development.
- Before release, publish or pin every provider change.
- Run `GOWORK=off go test ./...` in every consumer so its committed `go.mod`
  proves the build is reproducible without the developer workspace.
- Use WB dependency propagation only with exact published versions.

## Test the real Telegram update shape

An inline query has a platform user but no chat ID. Reusing the ordinary
message identity path caused invitations to fail even though message and
callback tests were green.

- Keep identity linking independent of chat state.
- Cover message, callback-query, and inline-query updates separately.
- Verify both webhook-response methods and ordinary Bot API HTTP calls.
- Treat Telegram-shaped `400` responses as conformance failures, not generic
  transport errors.

## Persist facts, render language

Persisting English deal descriptions and AI warning sentences made complete
Russian output impossible and made legacy data unsafe to display.

- Persist stable reason codes plus typed data.
- Render complete sentences at the UI boundary.
- Map only exact known legacy strings; sanitize unknown prose to a generic
  typed fallback.
- Exercise singular/plural forms and unknown legacy values in both languages.

## Separate turn identity from presentation revisions

Changing a hand layout or refreshing a player's locale incremented the record's
global revision. Timer workers treated that harmless presentation write as
gameplay progression and silently abandoned the turn.

- Timer deliveries retain a complete turn identity: nonce, deadline, deal,
  phase, current seat, and controlled hand.
- Retry revision-only conflicts while that identity is unchanged.
- Reject the delivery when genuine game progression changes the identity.
- Test both races deterministically; timing-based tests are insufficient.

## Make black-box players deterministic and rule-aware

“Click the first legal action” made the test player pass every auction. The
engine correctly ran for more than 1,000 deals without reaching settlement.
Robot-only edits were also briefly mistaken for missing human actions.

- Choose actions by semantic payload, not keyboard position.
- Wait through turns where the human has no legal action.
- Use deterministic, test-host-only short scoring targets for settlement
  journeys; never change production rules to make an E2E test fast.
- Keep separate assertions for onboarding, invalid-move recovery, timer/AWOL,
  invitations, gameplay decisions, and final wallet settlement.

## Treat the persistent card as a state machine

Telegram UX regressions often preserve valid callbacks while exposing the wrong
controls at the wrong time.

- Decision states show only the current legal decision.
- `View settings` appears only while the viewer is waiting.
- Every submenu has one predictable return path.
- Invitations edit the lobby in place and expose no raw token or URL.
- Assert message identity, edits, labels, row grouping, and absence of
  forbidden controls—not only successful callbacks.

## Release checklist

1. Provider repositories: focused tests, full tests, race, vet/typecheck, and
   `git diff --check`.
2. Publish exact provider versions.
3. Propagate versions through consumers with WB.
4. Run all consumers with `GOWORK=off`.
5. Run the full Sneat-Go + Chatwright black-box suite.
6. Run a non-deliverable live Bot API conformance probe for newly introduced
   wire shapes.
7. Deploy only after the declared graph and black-box journeys are green.
