## RUN-MODE-1: one switch puts a whole Factory run on YOLO, and each stage can have its own mode (11 December 2026)

Why. YOLO-SWITCH-1 made the outcome's approvals switch easy to find, but a run on YOLO still stopped at every stage
decision, because "Who decides when a stage stops" was a separate setting folded into Settings for this outcome. The
person had no single way to let a whole run go without them, could not see the mode from the pipeline, and could not
treat one stage differently (for example ask on Plan, YOLO on the rest).

What changed.

- Run mode is YOLO when approvals are YOLO and Gaffer decides; Ask me when neither; Partly YOLO otherwise
  (`runMode` in `gafferOutcome.ts`). The Factory list's switch and a new line under the pipeline's stages turn both on
  or off together, after the existing confirmation (now "Put this whole run on YOLO?"). Merges are unchanged: they
  still wait unless separately allowed on YOLO. The Settings row shows Run mode; Who decides stays as the finer control.
- A stage has `stageMode` (`store.GafferOutcomeStage.Mode`): `yolo`, `ask`, or empty to follow the run. A YOLO stage
  starts without approvals and Gaffer takes its decisions; an Ask me stage does neither, whatever the run says. Set
  from the stage panel (Follow the run / YOLO / Ask me, YOLO confirmed in place) via
  `POST /api/v2/gaffer/outcomes/{id}/sessions/{key}/stages/{at}/mode`, which needs Allow YOLO and `confirmed` for yolo.
  A running stage's session is switched at once; the answer says when it could not be.
- The server reads the stage's mode, through `stageYolo`/`stageAutomation`/`pieceYolo`/`pieceAutomation` in
  `internal/gaffer/outcome_decide.go`, wherever it read the outcome's: stage launch and the in-flight launch check,
  decisions and applying them, verify's delivery decision, usage failover, steering, tier raising and the worker
  checks. `SetOutcomeYolo` leaves a stage in hand that has its own mode alone. `AutomatedGafferOutcomes` also lists
  outcomes with any YOLO stage. Send back keeps a stage's mode.
- The stage line marks each stage that runs on YOLO.

Tests. `TestAStageCanHaveItsOwnMode` (gaffer): a running stage switched to YOLO, a stage set to ask staying asked when
the run goes on YOLO, an unknown mode refused. `gafferOutcome.test.mjs` covers `runMode` and `stageOnYolo`.
`factory-decision.e2e.mjs` drives the run switch (both requests) and a stage's own mode; `factory-pieces` and
`gaffer-factory` e2e follow the new labels.

Not checked. No live machine: a real session's switch on a stage change was only exercised with the fake starter.
The MCP outcome view still reports only the run's approvals and decisions, not stage modes. The 390 px dark view of
the stage panel was not screenshotted.
