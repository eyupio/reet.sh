## FACTORY-OUTCOME-LOOK-1: Colour and motion through a Factory outcome's plan, microVM and start (24 December 2026)

**What changed.** The New Factory outcome flow now gives each stage of the launch a clear visual state without adding
new copy or changing what the controller reports.

- `GafferOutcome.svelte`: the planning panel gets Gaffer at work, a three-part progress rail, a moving sweep, colour for
  sent, active and failed steps, and a timeline through the existing step list. The confirm screen's **Runs on** row
  carries a drawn microVM badge when pipelines run in a VM, each permission row has a colour dot, each planned pipeline
  is a card, and the readiness and sheet status lines are tinted banners. The results step leads with Gaffer beside the
  outcome as a serif heading, a launch trail from Plan through microVM (when the outcome uses them) to Sessions, a
  tinted status banner with a live progress meter, attachment chips, and one card per pipeline. Each card reads its
  phase from the controller's state and note (queued, waiting for a VM place, making the microVM, starting the session,
  stage under way, done, failed or not followed), colours itself from the shared status palette, draws a phase icon,
  and shows a three-segment launch journey with the active segment flowing. Starting cards carry a spinner,
  `Open session` is a pill with an arrow, and cards settle in with a short stagger.
- `api.ts`: adds the controller's `vm` record and `eachInVm` to the outcome types, so the interface can read the
  microVM's preparing state without guessing from the note.
- `gafferOutcome.ts`: exports `outcomeLaunchPhase`, `outcomeLaunchTone` and `outcomeLaunchTrail` so the launch phase
  mapping and trail are pure and covered by unit tests.

Motion is behind `prefers-reduced-motion: no-preference`, and every colour comes from the existing tokens and
`color-mix`.

**Checked.** `npm run build` (vite), `npx svelte-check --tsconfig ./tsconfig.json` (0 errors, 0 warnings), `npm test`
(173 test files passed, including the 61 in `gafferOutcome.test.mjs` with new launch phase, tone and trail cases, and
`theme.test.mjs` with no literal colours in components), `impeccable detect --json --changed` (clean), and
`tests/gaffer-outcome.e2e.mjs` against a fresh preview build (passed, with the results and planning screenshots looked
at in light desktop and dark phone). The existing text contracts the outcome tests assert (progress step wording,
result line, session list item text, step labels) are unchanged.

**Not checked.** The other Playwright browser suites and a live machine; no Go files changed.
