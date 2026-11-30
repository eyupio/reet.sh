## FACTORY-PIPELINE-DEPENDENCE-1: Gaffer keeps work that depends on a design in one pipeline (30 November 2026)

An outcome was approved with three pipelines started at once: the first wrote an audit and work-off plan, and the next
two were meant to implement its recommendations. Pipelines of an outcome run side by side, each in its own worktree, and
a handover only travels between stages of one pipeline, so the two implementations could neither wait for nor read the
audit; they designed again on their own and could drift from it. The engine is right to run pipelines as peers; the
plan was the problem.

**What changed**

- The planning prompt (`internal/gaffer/outcomes.go`) now tells the model never to make one session's output another's
  input: an audit, design or plan that later work would follow is the first stage of the same pipeline, not a session
  of its own. The rule sits beside the existing “two sessions never edit the same code”.
- The plan review (`web/src/lib/GafferOutcome.svelte`) says pipelines start together and cannot see each other's work,
  so a design and the work that follows it stay in one pipeline. The add-to-a-running-outcome hint says an added
  pipeline joins the ones already running, which cannot see its work.

**Left as it was**

- No cross-pipeline dependency or gating in the controller. If a person genuinely needs one design to feed several
  pipelines, the design has to finish in its own outcome first and its words go into the later pipelines' briefs;
  `continues` adds pipelines immediately, so it does not sequence them.
- The prompt rule is guidance to a model, not validation; a hand-written dependent plan is still accepted, now with
  the note beside it.

**Checked**

- `go test ./internal/gaffer` passes. `testdata/plan-request-without-pathways.json` was updated because the system
  prompt is part of the request; its pathway regression assertions still hold.
- `npm run check` in `web/` passes: 138 test files and svelte-check, no errors or warnings. No browser run: the copy
  change is one sentence in an existing hint, and the existing e2e assertions match that hint by prefix.
