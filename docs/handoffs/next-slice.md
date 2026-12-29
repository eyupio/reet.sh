# Handoff: plan the next roadmap slice

Written 29 December 2026 for the session that takes over. The candidates were checked against the code at `b828de08` by
one reader, then by a second who tried to refute them. Check line numbers and claims again before relying on them.

This file grants nothing. What may be built or merged is for the owner to say in the session that does the work.

## 1. Where things stand

Merged in the last session, newest first:

| Pull request | What |
| --- | --- |
| RESTART-LOOK-TEST-4 | tests only: a restart test no longer depends on the 10 second loop |
| #1455 | an acceptance is logged before what follows it (DELIVERY-LOG-ORDER-6) |
| #1454 | Gaffer sends back or waits on GitHub's checks after the verify stage (DELIVERY-CHECKS-4) |
| #1453 | a merge conflict goes back to the code stage (GATE-CONFLICT-4D) |
| #1452 | a restored YOLO chat is asked about again (YOLO-RESTART-3B) |
| #1451, #1450 | a later stage that could not start waits for the person; a stopped merge approval is asked for again |
| #1448, #1447 | No YOLO in this project |

- `b828de08` (#1454) never published its binary release, for the log order that #1455 fixes, and `50aad79b` (#1455) never
  published its image, for the test that RESTART-LOOK-TEST-4 fixes. dev.reet.sh was seen running `b828de08` on 29 December
  2026 (`curl https://dev.reet.sh/api/version`): it should move to RESTART-LOOK-TEST-4's merge commit, or a later one.
- #1393 ("Leave microVM projects out of start choices") is open, conflicts with main, and is not ours. It touches no file
  of the crew slice below. Look at it before changing the start dialog.

## 2. What to do

1. Read this file, AGENTS.md, CONTRIBUTING.md, docs/roadmap.md, docs/handoffs/stage-4.md and stage-5.md.
2. See that main is green at its head, image and binary release included. If it is not, find the cause first.
3. Ask the owner which slice to plan: one question, the recommendation first.
4. Plan it with a workflow. Ask only the decisions that are the owner's, one at a time. Do not build until they say so.

## 3. Candidates

None needs a machine update or a migration unless it says so. All can be built and tested on fixtures.

### Recommended: check the crew before start (stage 3B, small)

**What happens now.** The saved crew puts a stage on an agent the project's machine does not have. The check says it would
start, the start is saved, and the pipeline fails only when that stage launches. When it is a later stage, the earlier
ones have already done (and spent) their work. The page mostly protects people: it swaps a missing agent and says so, and
a pathway holds Approve. The gap is in MCP starts and adds, other HTTP clients, a template launched straight through the
API, and on the page a pathway with no Verify stage whose criteria add one on the saved heavy crew.

**Why.** `outcomeAgentMissing` (`internal/api/start_resolution.go`) reads only named agents and skips a blank stage. A
blank stage takes its crew member later, in `outcomePieces` (`internal/gaffer/outcome_runs.go`).

**Smallest fix.** One helper in `internal/gaffer` that judges the finished plan against the machine's last report and
refuses the first stage whose first-choice agent it cannot run, naming the stage, pipeline and agent. Call it in
`planOutcome` after the trust and YOLO refusals, and in `addPipelinesOnce` before it saves; only when the pipelines do not
run in microVMs. A pipeline with no stages runs on the outcome's own agent, so judge that too. A machine that never
reported its chats is left to launch. About 30 lines of Go, tests and docs. In a trial, eight `internal/gaffer` tests
failed because their fixture machine does not list the agents they use: make the fixtures report them, keep the
assertions.

**For the owner.** (1) Refuse, or fall back to the outcome's own agent? Suggested: refuse. (2) The first choice is missing
but its backup is there: refuse, or start on the backup? Suggested: refuse for now. (3) Does a missing backup hold a
start? Suggested: no.

**Risks.** Someone who meant to install the agent before a late stage is refused at once. The answer is as fresh as the
machine's last report, so the refusal at launch stays. In the pathway case the page shows the reason only after Approve.
`raiseTier` (`outcome_manage.go`) has a similar gap and is separate.

### A way out when an approved merge waits for a check that never ends (stage 4, small to medium)

**What happens now.** After a merge is approved, a check that never ends or never reports holds the pipeline with no time
limit. It is listed as running, not under Waiting for you, and has no Send back.

**Smallest fix.** Let the person send back a pipeline held at its merge stage while it has no session and no unanswered
launch, checked again inside the write as `gateSendsBack` does, and show Send back then (`PipelineDetail.svelte`). Tell
this wait from a merge that is starting by the stage kind and the missing session, not by the note's words.

**For the owner.** Does a long wait move to Waiting for you, and after how long? The one hour they chose covers only
Gaffer's wait after the verify stage.

**Risks.** The merge launch may be under way as the button is pressed: the write must win before a session is asked for,
or be refused.

### Factory asks Allow YOLO first (stage 3B, small to medium)

**What happens now.** Allow YOLO is turned off in Settings while a run is on YOLO. Its next stage is refused only at the
launch, and "Continue on Ask me" is not offered, though it is when a project forbids YOLO. "Run this stage again" ends the
open session first and is then refused, and a pipeline with its own microVM has the VM made first. Nothing starts on YOLO
against the setting.

**Smallest fix.** `yoloRefusal` (`internal/gaffer/outcome_no_yolo.go`) also reads `terminal_allow_yolo`; unread is refused
with "Try again". Add `yoloAllowed` to `GET /api/v2/gaffer/outcomes` and let `askMeInstead` (`factoryList.ts`) accept
either reason. Home reads only the outcomes today (`listGafferOutcomes`), so it must read the whole answer.

**For the owner.** Should "Continue on Ask me" be the answer here too? Suggested: yes, same button and words.

### Small ones, good to pair

- **A pipeline at Ready to merge does not notice a merge made by hand on GitHub** (small, server). `reconcileMerged`
  (`outcome_merge.go`) takes only `following` rows. Take `ready_to_merge` too, through a query of its own
  (`outcome_orphans.go` shares `FollowedGafferOutcomes`), about once a minute (`checksEvery`), not every 10 seconds: each
  read asks the machine. No decision needed.
- **Your own send-back does not tell the agent what GitHub holds against the work** (small). `sentBackWords` passes no
  held list; build it as `verifyDecides` does. Keep room for the person's notes in the 2,400 bytes. No decision needed.
- **Starting several projects at once ignores GitHub's latest** (small, server). `selectionRunStart` does not go through
  `isolatedBase`; give it the base already settled, not an empty one. No decision needed.
- **A started issue comes back as new** (very small). Only the 30 newest outcomes are kept, and a dropped one's open issue
  is listed again. Hide it in the same transaction. For the owner: is "hidden, with Bring back" enough? Suggested: yes.
- **A restored chat still says YOLO when the machine's own switch is off** (very small, server). It asks first, so it is
  safe, but the label is wrong. `settleYoloRecheck` (`internal/terminalbroker/project_yolo.go`) should read the machine's
  reported ability too.
- **The Allow YOLO text in Settings** (very small). It is one switch for the whole server but says "this account", and
  "Each session still needs its own confirmation" is not true of a Factory run.
- **"Review the work order" in Start an agent on every page** (stage 2, small to medium, page only). Only Home passes
  `onhandoff`. Passing it is not enough: `App.svelte` also works out the layout and current tab from the address.

### Not suggested now

- **Hold back when GitHub's auto-merge is on.** The risk is real: a pushed fix can merge before it is reviewed. The owner
  was asked on 29 December 2026 and chose no exception. Raise it again only with something new.
- **Say whether a cost was on a subscription or paid by use** (stage 6). Needs a machine update and a migration, and
  machines do not report the kind truthfully yet.
- **Hold new Factory work on one machine**, and **issues from several projects**: scoped in section 5 of
  [no-yolo.md](no-yolo.md).
- The supervised backlog ([backlog-trial.md](backlog-trial.md)) is the owner's to run.

## 4. Choices the owner has made that still bind

- Where Gaffer decides, it sends back by itself everything the merge gate does, within the limit of 3, and waits one hour
  for running checks. After that the delivery is the person's. Conflicts stay the merge gate's.
- A stage refused at its start waits for the person. A restored YOLO chat is asked about again after a restart.
- No spending limits yet (28 December 2026).
- No YOLO covers reet's YOLO only; Codex's own "Let Codex decide" stays allowed.

## 5. Rules of work

Section 4 of [no-yolo.md](no-yolo.md) still holds: no real provider costs, credentials or deploys; fixtures only; nothing
sent to agents automatically; dev.reet.sh is for reading only and the owner clicks every reet decision; never weaken, skip
or retry a test to get green; never merge anyone else's pull request. Ask with options, one decision at a time, the
recommendation first. Keep updates short and plain.

Learnt since:

- Codex reviews once, as a draft is marked ready. For a review of a later commit: `ccr/convert_to_draft`, then
  `ccr/ready_for_review`. Its comment holds `"code_review":{"commit_sha":...,"status":"completed"}`: check that sha before
  merging.
- Open the pull request with its number already known to the docs, or push the number at once: a second push cancels the
  first one's checks.
- `internal/gaffer` under `-race` takes about 3 minutes in three parts at once: compile it with `go test -race
  -gcflags=modernc.org/sqlite/lib=-race=false -c`, list its tests with `-test.list`, and run each third. `internal/api`
  takes about 50 minutes whole; CI runs it in four shards.
- The binary release runs the whole Go suite again on main. A test that fails one time in forty shows up there: reproduce
  it with eight copies at once (`-test.run`), on main and on the commit before, and fix the cause.
