# Handoff: plan the next roadmap slice

Written 29 December 2026 for the session that takes over, and brought up to date by the one that built CREW-CHECK-3B. The
candidates were checked against the code at `b828de08` by one reader, then by a second who tried to refute them. Check line
numbers and claims again before relying on them.

This file grants nothing. What may be built or merged is for the owner to say in the session that does the work.

## 1. Where things stand

Merged in the last session, newest first:

| Pull request | What |
| --- | --- |
| CREW-CHECK-3B | a start is refused when the crew puts a stage on an agent the machine does not have |
| #1456 | tests only: a restart test no longer depends on the 10 second loop |
| #1455 | an acceptance is logged before what follows it (DELIVERY-LOG-ORDER-6) |
| #1454 | Gaffer sends back or waits on GitHub's checks after the verify stage (DELIVERY-CHECKS-4) |
| #1453 | a merge conflict goes back to the code stage (GATE-CONFLICT-4D) |
| #1452 | a restored YOLO chat is asked about again (YOLO-RESTART-3B) |
| #1451, #1450 | a later stage that could not start waits for the person; a stopped merge approval is asked for again |
| #1448, #1447 | No YOLO in this project |

- `d768d3c8` (#1456) was green on main, image and binary release included. dev.reet.sh was still seen on `b828de08` on 29
  December 2026 (`curl https://dev.reet.sh/api/version`): it can move to CREW-CHECK-3B's merge commit once that is green.
- #1393 ("Leave microVM projects out of start choices") is open, conflicts with main, and is not ours. Look at it
  before changing the start dialog.

## 2. What to do

1. Read this file, AGENTS.md, CONTRIBUTING.md, docs/roadmap.md, docs/handoffs/stage-4.md and stage-5.md.
2. See that main is green at its head, image and binary release included. If it is not, find the cause first.
3. Ask the owner which slice to plan: one question, the recommendation first.
4. Plan it with a workflow. Ask only the decisions that are the owner's, one at a time. Do not build until they say so.

## 3. Candidates

None needs a machine update or a migration unless it says so. All can be built and tested on fixtures.

### Recommended: a way out when an approved merge waits for a check that never ends (stage 4, small to medium)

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

### A backup the machine does not have (stage 3B, small)

**What happens now.** Left open by [CREW-CHECK-3B](log/CREW-CHECK-3B.md): when a plan runs low (`balanceStage`) or hits its
limit (`recoverPipelineWorker`, `automatic`), a stage can move to a backup the machine cannot run, and is refused at that
launch. `raiseTier` on a send-back, and a stage edited on the page (`outcome_stage_edit.go`), can do the same.

**Smallest fix.** Skip a backup the machine says it cannot run and try the next, and refuse the other two, with
`agentsOnMachine`'s test. **For the owner.** When no backup can run after a limit: wait for the plan, or stop as now?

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
- A crew agent the machine does not have is refused, never swapped by the server. A machine that is away is not judged: its
  work waits (29 December 2026).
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
