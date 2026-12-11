## GAFFER-STOPS-1: Gaffer's usage-limit and unconfirmed-delivery stops say why, and recheck at the click (2026-12-11)

Stage 0 and 1 of the Gaffer foreman plan, for two stops only. Base `10c599d` (main after #1123). #1124 (an outside agent
as a Factory controller) was open and untouched; Desk items stay out of Home and the bell as #1123 made them.

**What was already on main**: the usage-limit card with its backup and another-model buttons on Home, the Factory and the
session; the shared entry rule in `whatWaits.ts`; receipts for worker instructions and the unconfirmed state.

**What changed**
- `RecoverPipelineWorker` (a person's press, never the automatic path) now declines when the stopped session is open and
  its worker is not halted ("working again"), when the pipeline left that session or stage ("moved on", before it said
  "no further backup"), and when the stage's machine does not list the backup's agent or could not be read. Nothing is
  launched and the stopped session is left alone.
- The outcome view carries `nextUsageBackupState` (`available`, `unavailable`, absent when unread) and the goal overview
  `workerUsageLimitedAt` (the worker status time). Both are read-only facts; no new permission, route or stored state.
- Web: `factory/stops.ts` words the evidence line and the receipt states; `Need.evidence` is drawn under the cause on
  the card, the detail and the session decision. A backup is "the backup" only when `available`; `unavailable` is not
  offered; absent reads "saved backup" and "not verified". A goal with a worker approval is never a usage-limit card.
- An uncertain, blocked or removed receipt gives the Home entry a cause, a chip and an evidence line (`whatWaits.ts`),
  and the floor card a problem callout with **Check delivery** (re-reads the goal overview; `aria-disabled`, not
  `disabled`, so focus stays). A read that fails or is overtaken says "Delivery could not be checked. Nothing was sent." and never "Receipt read again". "Handed to worker" is now "Accepted by the worker, not completed".

**Checked**: `go test ./internal/gaffer ./internal/store`; `web` `npm run check`; `tests/gaffer-stops.e2e.mjs` (fixture
APIs only) at 1280 light and 390 dark, red on the old build and green on the new; the existing Factory decision,
followed-sessions, attention, Gaffer Factory and floor browser suites.

**Not checked**: a physical Android keyboard, a live machine or provider, live GitHub, the 320 px width in the browser
fixture beyond the horizontal-scroll check, a real viewer account against the server.

**Not done (design review findings kept for later)**: the Run mode / YOLO lines above the primary button on the limit
card, folding "Open the session" into Details, the compact list item showing no cause beside an open detail, the detail
bar covering text, the "Recommended" pill on a default recommendation, focus loss on `disabled={busy}` elsewhere.

**Stage 2 continuation**: opt-in read-only PR watch, only from a session or pipeline with a resolved repo and PR; one
watch per owner and PR; reuse the existing authorised GitHub read path; observation time, head SHA and completeness
stored, unchanged polls make no model call, a changed head clears green.

**Captures**: before/after pairs (390 px dark phone, 1280 px light desktop) are in `docs/handoffs/gaffer-stops-1/`; the
same run is `REET_STOPS_CAPTURE=1 node tests/gaffer-stops.e2e.mjs` against a built UI, with fixture data only.
