## CREW-VERIFY-1: A work order's crew reaches the verify stage (2026-12-04)

A work order's `crew:` line gave its agent, model, effort and backups to each stage of the tiers it named, but not to
the verify stage of a pipeline with acceptance criteria. That stage is added after the crew is applied, so it had no
agent and took the saved crew for its tier, even when the order's crew named that tier. Seen live: `standard=codex/...`
with two criteria put code and review on Codex and verify (standard) on the saved OpenCode model. The dry run
(`reet_check_work_order`) showed the same wrong plan, since it starts from the same input as a start.

**Server (`internal/api/gaffer_crew_options.go`)**

- `applyWorkOrderCrew` now adds the verify stage first with `gaffer.WithVerifyStage`, and the loop that follows covers
  it, with the tier `gaffer.DefaultStageTier("verify")` gives (standard). `WithVerifyStage` adds none when the
  pipeline already has one, so the later calls in `outcomePieces` and `resolveStageSkills` add no second.
- `applyWorkOrderCrew` has one caller, `mcpApplyCrew`, which both `reet_start_outcome` and the dry run reach through
  `mcpStartInput`. The pasted work order in the browser sends its crew as the outcome's own crew, which `outcomePieces`
  resolves after the verify stage exists, so it reads as already right (read in the code, not run).

**Checked**

- `gaffer_crew_options_test.go`: a work order with criteria and `crew: standard=claude/model-02/high` plans and saves
  its verify stage on that agent, model and effort; with criteria and no crew line verify stays on the saved crew; with
  a crew and no criteria there is no verify stage. The first failed before the change, with verify on the saved
  OpenCode model.

**Not checked / left**

- A work order that names a `pathway:` has the pathway's stages added by `mcpUsePathway`, after the crew is applied,
  so the crew does not reach those stages either. Not tried here, and not changed.
