## VERIFY-CREW-4C: New Factory outcome sends the verify stage on the dialog's crew (21 December 2026)

Follow-up to INDEPENDENT-VERIFY-4C in [stage-4.md](../stage-4.md), one of its known gaps. The person chose it while the
checkpoint C trial waits.

A pipeline with acceptance criteria runs a verify stage, which the server adds (`gaffer.WithVerifyStage`). New Factory
outcome sent only the stages it showed, so the server filled the verify stage from the saved crew's Heavy tier. A work
order's Heavy suggestion, or a Heavy worker the person changed in the dialog for this outcome, never reached it. In the
start matrix, with no crew saved, that left the verify on the code stage's worker, where MCP with the crew switch gave it
the work order's Heavy suggestion; there Gaffer could not accept the delivery started from the browser.

- `withVerify` (`web/src/lib/gafferOutcome.ts`) mirrors `WithVerifyStage`: with criteria, a verify stage after the work and
  before a closing merge, none twice and none for a pipeline that only merges. The dialog's sent stages and its machine
  readiness line use it, so the verify stage is sent on the dialog's Heavy worker with its backups, shows as its own row
  in the plan review and confirm launch (where its agent can be changed like any other stage), and an agent the machine
  lacks for it holds Approve.
- `TestStartMatrixDelivery`: New Factory outcome's request now carries the verify stage, and the recorded difference with
  MCP under the crew switch is gone; only the fixed limits differ.

A template's readiness line now names the verify stage with the tier it runs on ("used by Review and Verify"): the server
puts a template's verify on the Heavy crew the dialog sends, so a missing Heavy agent held it too.

Tests: `web/tests/work-order.e2e.mjs` checks the request of a work order's start, its add to a running outcome, and the rows,
readiness and bulk edit; it fails without the change (the request has no verify stage). `gafferOutcome.test.mjs` covers
`withVerify`.

**Not done:** the hint under the stage chips still counts the stages chosen, not the verify stage criteria add. A template
or a pathway places its own stages as before. Browser suites rerun against the built UI with the change: work-order,
factory-templates (its readiness wording updated), gaffer-outcome, gaffer-factory, factory-delivery, factory-controller and
workbench all pass. No microVM code changed.

CI: the `native service (ubuntu-latest)` job stalled in its broker and PTY step until its 25-minute limit, with no log
kept and no Go timeout fired. It was recorded in `docs/handoffs/flaky-tests.md`, then re-run once on the same commit and
passed in the usual 1.5 minutes. Cause not found.
