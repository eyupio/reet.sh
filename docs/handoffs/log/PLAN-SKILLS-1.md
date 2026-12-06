## PLAN-SKILLS-1: the plan step lists the skills each stage will carry before you approve (5 December 2026)

Why. A person approved a plan without seeing which skills its stages would carry: the pathway's, their pins and tag
matches and the crew's verify skills were settled only at the start, and showed afterwards in each stage's panel.

What changed.

- `POST /api/v2/gaffer/outcomes/check` (new, same access as the create route) takes the create route's body, with no
  `requestId` needed (one sent is ignored), saves nothing and answers `{"pipelines":[{"title","stages":[{"stage","skills":
  [{"id","name"}]}]}]}`: each stage by its label (a custom stage by its own name) with the skills it would hold, `[]`
  when none. Its refusals are the create route's own, because the two share one function, `outcomePlan`
  (`internal/api/gaffer_outcomes.go`): decode, the remote-session and YOLO gates, the pathway's stages, `resolveStageSkills`.
  The create route adds the replay of a request asked again before the pathway is read, and `CreateOutcome`; the check
  adds `DryRunOutcome` and no receipts (`recordAddedSkills` is not called).
- `PlanSkills.svelte` (new) reads the check 650 ms after the plan last changed and shows `Skills each stage will carry`,
  one line per stage that has any (`<pipeline> · <stage>: <names>`), or `No stage carries a skill.`, with the sentence
  that says where they come from and that they are changed on the pipeline once the work has started. While the first
  read is under way it says `Reading the skills each stage will carry…`; a refusal shows nothing, since the approve
  button's own blocker says it. `GafferOutcome.svelte` builds the plan body in `planBody()`, which `approve()` also uses.
  `checkGafferOutcome` and its type are in `api.ts` with no new import.

Not built. Choosing a stage's skills in the plan step: an editor needs a client-set skills list on the create route.
