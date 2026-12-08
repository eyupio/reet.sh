## PLAN-STAGE-CUSTOMISE-1: per-stage agent, model, effort and skill visibility and customisation in the outcome plan review (2026-12-08)

Why. On the plan review step of a Factory outcome, each pipeline stage only offered a crew tier selector (Heavy, Standard
or Light), pathway stages were read-only, and each stage's skills were shown only as a read-only summary at the foot of
the dialog. People could not see skills inline per stage or override a single stage's agent, model, effort or skills
before approving.

What changed.

- **Server (`internal/gaffer/outcomes.go`, `internal/gaffer/outcome_runs.go`, `internal/gaffer/pathways.go`,
  `internal/api/skill_buddy_factory.go`, `internal/api/gaffer_outcomes.go`)**:
  - `OutcomeStageInput` gained optional `SkillIDs *[]string` (`json:"skills,omitempty"`). Nil keeps automatic skill
    resolution (pins, tag matches, crew verify skills); a non-nil slice sets the stage's exact skills (and `[]`
    explicitly suppresses automatic skills). `loadChosenStageSkills` validates shape (`SkillsShapeOK`, up to 2 distinct
    skills), loads each skill via `stageSkill`, and enforces the 6,000-byte guidance and opening-prompt limits on both
    outcome create/check and add-pipelines routes.
  - `OutcomeSession` gained optional `StageOverrides []OutcomeStageOverride` (`json:"stageOverrides,omitempty"`) for
    pathway runs, allowing per-pipeline, per-stage overrides of agent/model/effort/Cline source and/or skills by
    zero-based stage index without modifying the saved pathway. Overrides without a pathway, duplicate indices, out-of-range
    indices and worker fields without an agent are refused.
  - `POST /api/v2/gaffer/outcomes/check` now includes optional `part` on stage rows so split stage parts match
    unambiguously.
- **Web helpers (`web/src/lib/api.ts`, `web/src/lib/gafferOutcome.ts`, `web/src/lib/factory/pathways.ts`,
  `web/src/lib/factory/launchReadiness.ts`)**:
  - Added per-stage `workers`, `skills` and `pathwayOverrides` state on `PlanSession` (and `worker`/`skills` on
    `StagePart`), updated `stagePlan` to emit per-stage workers (with no tier backups) and explicit `skills` only when
    set so uncustomised payloads remain unchanged, and added `resolvePathwayRuns` override support plus the `'stage'`
    readiness source (`Custom for this stage`).
- **Web UI (`web/src/lib/factory/StagePlanEditor.svelte`, `web/src/lib/factory/StageParts.svelte`,
  `web/src/lib/factory/PlanSkills.svelte`, `web/src/lib/GafferOutcome.svelte`)**:
  - Every stage row (standard stages, split stage parts and pathway stages) now displays its effective skills inline
    under its launch readiness line and offers a `Customise` toggle opening `StagePlanEditor`.
  - Pathway stage overrides are keyed by pathway ID and stage identity (`pathwayStageKey`) so switching pathways or
    reordering pathway stages never applies one stage's overrides to another.
  - `StagePlanEditor` switches between following the crew tier / pathway and picking a custom agent, model, effort and
    Cline billing source for that stage only, and lets the person add, remove or reset the stage's skills using the
    account's skills shelf (`GET /api/v2/gaffer/pathways/skills`, loaded lazily on first open).
  - `GafferOutcome.svelte` shares one debounced `POST /api/v2/gaffer/outcomes/check` read between the inline stage rows
    and `PlanSkills.svelte` (including when adding pipelines to an existing outcome via work order, using that outcome's
    context; if automatic skills cannot be read, stages show `Automatic (could not be read)` rather than `None`).

Checked.

- `go test ./internal/gaffer/... -count=1` and `go test ./internal/api -run "TestGaffer|TestPathway|TestSkillBuddy|TestOutcome|TestThePlanCheck|TestWorkOrder" -count=1`.
- `cd web && npx svelte-check --tsconfig ./tsconfig.json`, `npm test` (including `theme.test.mjs`, `typeScale.test.mjs`,
  and new unit tests in `gafferOutcome.test.mjs`, `pathways.test.mjs`, `launchReadiness.test.mjs`), and `npm run build`.
- Browser suites against the built UI: `gaffer-factory.e2e.mjs` (desktop light + 390 px dark, including standard stage
  and pathway stage customisation), `gaffer-outcome.e2e.mjs`, `pathways-choice.e2e.mjs`, `work-order.e2e.mjs` and
  `factory-templates.e2e.mjs`.
