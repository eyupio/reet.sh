## STAGE-SKILL-INSTALLED-1: a large or multi-file skill is used on a Factory stage through the machine's installed copy (5 December 2026)

Why. A stage's skills were pasted whole into its opening prompt, so a skill over the 6,000 bytes a stage holds (or a
SKILL.md over 12,000) could not be used on a stage at all, and a skill's other files never reached the worker (E-3,
decision D4).

What changed.

- `skillbuddy.Skill` has `Files int` (JSON `files`) and `Mode string` (JSON `mode`, `skillbuddy.ModeInstalled` =
  `"installed"`), both `omitempty`. `skillbuddy.Prompt` of an installed skill is `Skill guidance — <name> (<source>,
  revision <rev>): use the <name> skill, which is installed on this machine. Read its SKILL.md and the files beside it
  before you start.` and the closing line every skill has.
- `buddyLoad` sets `Files`. For a SKILL.md over 12,000 bytes it still returns its refusal, and beside it the skill with
  `Mode: "installed"`, so every caller that checks the error first is unchanged. The refusals for a missing SKILL.md
  and a skill that is not Active are named constants (`errNoSkillFile`, `errSkillNotActive`).
- `stageSkill(uid, id)` (new, `internal/api/skill_buddy_reach.go`): `buddyLoad`, then for a `library:` skill with more
  than one file or a prompt over `gaffer.MaxStageGuidanceBytes`, `Mode = "installed"` and no `Instructions`. It is used
  by `addStageSkill` (pins, tags and verify skills at approval), `buddyApply` for a Factory stage (the page and
  `reet_choose_stage_skill`), inspect on a Factory stage, `buddyFlagUnloadable` on a Factory stage, the
  `templateSkills` loader (pathways and templates), and the pin check in `skill_preferences.go`, so a large skill can
  be pinned. Sessions, `reet_load_skill` and the pathway shelf keep `buddyLoad` and still refuse it.
- `workerSkillRoot(tool)`: `claude` reads `claude`, `codex` and `cline` read `agents`, `opencode` reads `opencode`,
  anything else `""` (inventory agent names from `internal/scan`). Plan A's `store.SkillFoldersReadBy` has not landed;
  the comment says to derive this from it and drop the list when it does.
- `stageSkillReach(uid, agentID, tool, name)`: "" when the machine (found as `sessionMachine` finds one, alias
  resolved) has an Active installed skill of that name (any case) in that agent's folder, not a project's. Otherwise
  `<name> is not installed for <ToolName> on <host> yet. Open Skills to see that machine's progress, then try again.`;
  for an agent with no root `<name> is too large to paste into a prompt, and reet does not yet check where Google
  Antigravity reads installed skills. Choose a stage run by Claude Code, Codex, Cline or OpenCode, or a shorter skill.`
  (the agent's `ToolName`, with Antigravity written `Google Antigravity`); for a machine that is not the account's
  `<name> needs its installed copy, and this outcome's machine is not one of your machines.`
- Attach: `buddyApply` refuses an installed skill whose reach sentence is not empty (409, that sentence), judged with
  the stored stage's `Tool` (else the outcome's) and the outcome's `AgentID`; `buddyFlagUnloadable` puts the same
  sentence on the row. A pin is attached at approval without the check.
- Launch: `OutcomeLaunch.InstalledSkills` (new) names the stage's skills held by reference; `runOutcomeSession` sets it
  for the stage in hand, and `StartOutcomeSession` checks each with `in.Tool` before anything is sent and returns the
  sentence as its error ("Not started: …" / "The <stage> stage was not started: …"). A request already recorded is
  answered from its record and not checked again. Because the check uses the launch's tool, a stage whose agent changed
  after the skill was attached (failover or a stage edit) is judged for the agent that starts (Review Focus 4).
- Web: `BuddySkill` has `files` and `mode`; the preview of an installed skill says `This skill is used through its
  installed copy on the stage's machine: it is too large to paste, or it has files beside its SKILL.md.` in place of the
  text, with the same **Use for this stage**.
- Docs: `docs/skill-buddy.md` (Factory stages, `cannotLoad`), `docs/factory.md` (Pathways).

Folded in from review of Task 8 (`buddyMarkHeld`).

1. A held row is marked only when the stage can still be changed: a done or archived stage has no Remove.
2. It marks only on a refusal of the skill itself: switched off (built-in), not Active, gone from the library
   (`No longer in your library. …`, new wording for `ErrPrivateSkillMissing`) or a saved copy with no SKILL.md (`Its
   saved copy in your library has no SKILL.md now. …`, new). Any other error, such as storage that could not be read,
   leaves the row unmarked.
3. The "too large" message-prefix match is gone: a held skill is loaded with `stageSkill`, and one held by reference is
   marked only with its reach sentence when the stage's agent cannot read it on its machine. No message text is matched.
4. Tests: a done-stage case, a resolver-listed (pinned) held row marked, and the stage still holding its copy after the
   read, in `TestAHeldSkillThatIsSwitchedOffIsMarked`; `TestAHeldLargeSkillIsJudgedByItsReach`.

Tests. `TestAnInstalledSkillIsNamedNotPasted` (skillbuddy); `TestALargeSkillIsHeldByReference`, `TestStageSkillReach`,
`TestAStageIsNotStartedOnAnAgentThatCannotReachItsSkill` (nothing is sent; the same launch on Claude Code starts),
`TestALargeSkillIsAttachedWhereItsAgentCanReadIt`, `TestALargeSkillCanBePinned`, `TestAHeldLargeSkillIsJudgedByItsReach`
(api); `TestALaunchNamesTheSkillsHeldByReferenceForTheAgentThatStarts` (gaffer, Review Focus 4); an installed-skill case
in `web/tests/skill-buddy.e2e.mjs`.

Not built. Antigravity (it reads the shared folder only from version 1.5.16 and reet accepts 1.5.0; needs a version
check first); comparing the installed copy's digest with the library's revision (Skills already shows a machine that is
behind); a new connector report. A built-in skill is never held by reference. The inventory also records a `codex`
folder (`.codex/skills`); the table follows the plan (`agents` for Codex) until plan A's Reads table decides.

Review fix (Attach an automatically matched large skill only where its agent can read it). `addStageSkill` used
`stageSkill` for every resolver match, so a multi-file or large personal skill matched by a tag or named in the crew's
verify skills was held by reference with no reach check, and a stage could then fail at launch for a skill the person
never chose for it. Now `resolveStageSkills(uid, objective, sessions, where stageWhere)` takes where the outcome runs
(`stageWhere{host, tool}`: `outcomeWhere` from the project's machine and the outcome's agent at a start,
`existingOutcomeWhere` from the saved outcome when pipelines are added); a matched skill with `Mode` installed is
attached only when `stageSkillReachOn(uid, host, tool, name)` (the host half of `stageSkillReach`, new) is empty for the
stage's own `Tool`, else the outcome's, and is otherwise skipped as a skill that does not fit is. A pin is still
attached unchecked (`skillbuddy.PinnedReason`, new, tells it apart): its stage's agent may be chosen later and the
launch judges it. With no machine or agent known yet, a matched large skill is skipped. Pathway and crew saves accept a
large or multi-file skill, since the launch check covers reach. Test: `TestAMatchedLargeSkillIsAttachedOnlyWhereItsAgentCanReadIt`.

Second review fix (Judge a matched large skill for the agent that will start the stage). At approval a stage that
takes its agent from a crew tier has no `Tool` yet, so the reach of a matched large skill was judged for the outcome's
agent, not the tier's. `gaffer.StageAgent(stage, crew, tool)` (new, beside `DefaultStageTier`) names the agent a start
gives a stage: its own `Tool`, else its tier's (its kind's default tier when it names none) from the crew, else the
outcome's. `stageWhere` carries the saved crew (`resolveStageSkills` reads it), and `addStageSkill` judges reach for
`StageAgent`. A work order's crew is already on its stages' `Tool` (`applyWorkOrderCrew` runs before
`resolveStageSkills`), and a template launch loads its own skills without the resolver, so the saved crew is the only
crew this needs. The pathway shelf (`pathwaySkillLoad`) now uses `stageSkill`, not `buddyLoad`: a SKILL.md over 12,000
bytes or a multi-file skill is listed, at the size of the sentence that names its installed copy (about 300 bytes), as
a pathway save accepts it and a stage holds it; the line above that says the shelf keeps `buddyLoad` no longer holds.
Tests: `TestStageAgentIsTheAgentTheStartGivesTheStage` (gaffer, against `outcomePieces`),
`TestAMatchedLargeSkillIsJudgedForTheAgentItsStageStartsWith`, `TestPathwaySkillsListALargeSkillAtItsByReferenceSize`
(api).
