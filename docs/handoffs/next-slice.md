# Handoff: plan the Allow YOLO slice

Written 29 December 2026 for the session that takes over, and brought up to date the same day after MERGE-WAIT-4D merged.

**The owner has chosen the next slice: [Factory asks Allow YOLO first](#chosen-factory-asks-allow-yolo-first-stage-3b-small-to-medium).
Plan it. Do not build it until they say so.** That section was read against the code at `9649c55c`. The other candidates were
checked at `b828de08`. Check line numbers and claims again before relying on them.

This file grants nothing. What may be built or merged is for the owner to say in the session that does the work.

## 1. Where things stand

Merged in the last session, newest first:

| Pull request | What |
| --- | --- |
| #1460 | an approved merge GitHub keeps waiting can be sent back, and waits for you after an hour (MERGE-WAIT-4D) |
| #1459, #1458 | another session's: sign-in after the Maintenance page, and the web client audit's findings |
| #1457 | a start is refused when the crew puts a stage on an agent the machine does not have (CREW-CHECK-3B) |
| #1456 | tests only: a restart test no longer depends on the 10 second loop |
| #1455 | an acceptance is logged before what follows it (DELIVERY-LOG-ORDER-6) |
| #1454 | Gaffer sends back or waits on GitHub's checks after the verify stage (DELIVERY-CHECKS-4) |
| #1453 | a merge conflict goes back to the code stage (GATE-CONFLICT-4D) |
| #1452 | a restored YOLO chat is asked about again (YOLO-RESTART-3B) |
| #1451, #1450 | a later stage that could not start waits for the person; a stopped merge approval is asked for again |
| #1448, #1447 | No YOLO in this project |

- main is at `9649c55c` (#1460). All its checks and its binary release passed on 29 December 2026; its image was still being
  published when this was written. Look before relying on it. dev.reet.sh ran `9c58b1b9` (#1459) then
  (`curl https://dev.reet.sh/api/version`), and can move to `9649c55c` once that image is out.
- #1393 ("Leave microVM projects out of start choices") is open, conflicts with main, and is not ours. Look at it
  before changing the start dialog.

## 2. What to do

1. Read this file, AGENTS.md, CONTRIBUTING.md, docs/roadmap.md, docs/handoffs/stage-4.md and stage-5.md.
2. See that main is green at its head, image and binary release included. If it is not, find the cause first.
3. Plan the chosen slice with a workflow: read the code, draft, then have others try to refute the draft. Prototype the server
   part outside the branch if a claim needs proof.
4. Ask only the decisions that are the owner's, one at a time, the recommendation first. Then ask whether to build it. Do not
   build until they say so.

To start the new session, the owner can say: "Read docs/handoffs/next-slice.md and plan the Allow YOLO slice."

## 3. Candidates

None needs a machine update or a migration unless it says so. All can be built and tested on fixtures.

### Chosen: Factory asks Allow YOLO first (stage 3B, small to medium)

**What happens now.** An owner or admin turns **Allow YOLO** off in Settings (`terminal_allow_yolo`, one switch for the whole
server) while a run is on YOLO. Nothing starts on YOLO against the setting, because the launch itself asks
(`internal/terminalbroker/broker.go`, `ErrYoloNotAllowed`). But the Factory finds out late:

- The next stage is refused only at its launch. The page offers **Try again**, which is refused again, and not **Continue on
  Ask me**, which it does offer when the project forbids YOLO.
- **Run this stage again** ends the open session first and is then refused.
- A pipeline with its own microVM has the VM made first.

**Where the project's rule is asked today.** `yoloRefusal` (`internal/gaffer/outcome_no_yolo.go`) reads only the project's
`noYolo`. Its callers:

| Caller | When |
| --- | --- |
| `startsOnYolo` (`outcome_runs.go`, twice) | before a microVM is made, and before a session starts, after the merge gates |
| `againOnYolo` (`outcome_manage.go` twice, `outcome_balance.go` twice) | before a stage's session is ended to start again |
| the plan (`outcome_runs.go`), added pipelines (`outcome_manage.go`) | before anything is saved |
| `SetOutcomeYolo`, `SetStageMode` (`outcome_decide.go`), an agent's request for YOLO (`outcome_approval.go`) | before the run or a stage goes on YOLO |

The API asks the account's setting itself (`yoloSetting()` in `internal/api`) for a start, a template launch, putting a run or a
stage on YOLO, the answer to an agent's request, and that request over MCP. It answers 403 `yolo_not_allowed`. It does not
ask for **Follow the run** on a stage, nor for added pipelines.

**Smallest fix, to be tested by the plan.**

- Server: have `yoloRefusal` also read the setting, so all its callers follow. A setting that cannot be read is refused with
  "Try again", as `yoloSettingOff` (`internal/terminalbroker/project_yolo.go`) does, and never taken for off.
- API: add `yoloAllowed` to `GET /api/v2/gaffer/outcomes` (`gafferOutcomes` in `internal/api/gaffer_outcomes.go`).
- Page: let `askMeInstead` (`web/src/lib/factory/factoryList.ts`) accept either reason. Factory reads `/api/v2/settings/yolo`
  once, as it opens, so a later change is not seen. Home reads only the outcomes (`listGafferOutcomes`) and drops the rest of
  the answer, so it must read the whole one (`readGafferFactory`).

**Look out for**

- **The sentences.** They say "<project> does not allow YOLO". The setting needs its own, naming Settings. The API's 403 must
  still come first where it is given today.
- **Turning YOLO off must always work**, also when the setting cannot be read. `SetStageMode` reads the rule for every mode
  but `ask`, which includes **Follow the run** on a run that is not on YOLO.
- **Merges.** The rule is asked after the merge gates on purpose: a merge that starts no agent runs nothing on YOLO.
  `TestTheMergeGatesComeBeforeTheProjectsYoloSetting` holds that.
- **A launch already sent is taken up**, though YOLO is off since (`TestALaunchInFlightIsTakenUpWhereYoloIsForbiddenSince`).
- **Fixtures.** An absent setting means off. The `internal/gaffer` tests that run on YOLO never set it, so they will be refused
  until their fixture turns it on. That is a fixture change, not a weaker test. Count them first.
- `yoloRefusal` reads the store, so it is never asked inside a write.
- A stage at work goes on. Whether an agent already running on YOLO should be stopped is not part of this slice.
- `docs/factory.md` (Approvals) and [YOLO-RESTART-3B](log/YOLO-RESTART-3B.md) (last known gap) describe today's behaviour.

**Tests to copy:** `internal/gaffer/outcome_no_yolo_test.go` has a case for each caller, and `web/tests/gaffer-factory.e2e.mjs`
covers **Continue on Ask me** for a project (search for `noYolo:true`). `home-waiting` covers Home.

**For the owner.**

1. Should **Continue on Ask me** be the answer here too? Suggested: yes, the same button and words.
2. Only if the plan finds it matters: when the setting is turned back on, should a stage that was refused go on by itself?
   Suggested: no, it waits for the person, as every refused stage does.

**Could go with it:** the Allow YOLO text in Settings, listed under the small ones.

### A backup the machine does not have (stage 3B, small)

**What happens now.** Left open by [CREW-CHECK-3B](log/CREW-CHECK-3B.md): when a plan runs low (`balanceStage`) or hits its
limit (`recoverPipelineWorker`, `automatic`), a stage can move to a backup the machine cannot run, and is refused at that
launch. `raiseTier` on a send-back, and a stage edited on the page (`outcome_stage_edit.go`), can do the same.

**Smallest fix.** Skip a backup the machine says it cannot run and try the next, and refuse the other two, with
`agentsOnMachine`'s test. **For the owner.** When no backup can run after a limit: wait for the plan, or stop as now?

### Small ones, good to pair

- **Three held merges stop every new outcome** (small, server). An outcome whose merge waits for GitHub is still "starting",
  and only three may be (`store_gaffer_outcomes.go`). Do not count one that is only held at its merge. No decision needed.
- **A held merge asks GitHub every 2 seconds** (very small, server). `outcomeFollowEvery` is meant for the machine's queue;
  `checksEvery` would do for what GitHub says. No decision needed.
- **`reet_set_pipeline_merge` says it worked on a merge the person already approved** (very small, server). Wait for me does
  not withdraw an approval. It should say so.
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
- An approved merge that GitHub keeps waiting moves to Waiting for you after one hour, and still merges by itself if the wait
  ends (29 December 2026).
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
- Look for an older timing fault before calling a red test a flake. Two in the gaffer tests were found and fixed with #1460. Adding
  a delay with `go test -overlay` proves such a cause quickly.
- Stop a `vite preview` by the PID of its `node` process. The PID of `npx` leaves the server running.
- `internal/gaffer` under `-race` takes about 3 minutes in three parts at once: compile it with `go test -race
  -gcflags=modernc.org/sqlite/lib=-race=false -c`, list its tests with `-test.list`, and run each third. `internal/api`
  takes about 50 minutes whole; CI runs it in four shards.
- The binary release runs the whole Go suite again on main. A test that fails one time in forty shows up there: reproduce
  it with eight copies at once (`-test.run`), on main and on the commit before, and fix the cause.
