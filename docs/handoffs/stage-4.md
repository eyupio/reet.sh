# Stage 4: make delivery dependable

The live continuation note for [stage 4 of the roadmap](../roadmap.md#4-make-delivery-dependable). The plan below was approved
on 20 December 2026. Same process as stage 3: one slice per pull request, a regression test that fails without the change, a
handoff entry in `log/`, a changelog fragment where a person would notice, merge when green and reviewed.

## Progress

| Slice | Handoff entry | State |
| --- | --- | --- |
| 4A-1 A merged pull request is not merged again | MERGED-ONCE-4A | Merged in #1256 |
| 4A-2 The pre-merge gate reads GitHub | MERGE-GATE-4A | Merged in #1257 |
| 4A-3 Approving a merge twice records it once | MERGE-APPROVAL-ONCE-4A | Merged in #1260 |
| 4A-4 The ship gate fixture | SHIP-GATE-4A | Merged in #1261 |
| 4B-1 Uncertain is not failed | UNCERTAIN-LAUNCH-4B | Merged in #1262 |
| 4B-2 Supervision stopped, worker still running | NOT-FOLLOWED-4B | Merged in #1263 |
| 4B-3 Unavailable and retryable | WAITING-FOR-MACHINE-4B | Merged in #1264 |
| 4C-1a Independent verify | INDEPENDENT-VERIFY-4C | Merged in #1266 |
| 4C-1b The merge gate names everything | MERGE-GATE-NAMES-4C | Merged in #1267 |
| 4C-1c The same gate at acceptance | ACCEPT-GATE-4C | Merged in #1268 |
| 4C-2a The policy per project | DELIVERY-POLICY-4C | Merged in #1270 |
| 4C-2b Override with a reason | OVERRIDE-4C | Merged in #1272 |
| 4D-1 One limit on send-backs | SEND-BACK-LIMIT-4D | Merged in #1273 |
| 4D-2 A failed gate tells the worker | GATE-SENDS-BACK-4D | Merged in #1275 |
| 4D-3 Evidence outlives the session | ACCEPTANCE-KEPT-4D | Merged in #1276 |
| Follow-up: the verify stage takes the dialog's crew | VERIFY-CREW-4C | Merged in #1283 |
| Follow-up: the stage count counts the verify stage | STAGE-COUNT-VERIFY-4C | Merged in #1284 |
| Follow-up: a pipeline without criteria waits for its required checks at the merge | MERGE-CHECKS-NO-CRITERIA-4C | Merged in #1286 |
| Follow-up: MCP checks the machine for a launch it is not sure started | CHECK-MACHINE-MCP-4B | Merged in #1289 |
| Follow-up: MCP stops the worker of a pipeline nothing follows | STOP-WORKER-MCP-4B | Merged in #1291 |
| Follow-up: a required check past the machine's first 40 is found | CHECK-CAP-4C | Merged in #1294 |
| Follow-up: a pull request without a head commit makes the merge wait | CHECK-HEAD-4C | Merged in #1296 |
| Follow-up: an overdue unstable test, the workspace's loading shape | LOADING-WORKSPACE-FIX | Merged in #1298 |
| Follow-up: that test measures the workspace's own skeleton | LOADING-WORKSPACE-WAIT | Merged in #1300 |
| Follow-up: `gaffer-widget-ux` waits for Gaffer to be on the session | GAFFER-WIDGET-SCOPE-WAIT | Merged in #1302 |
| Follow-up: a commit pushed after the merge is approved is not merged unreviewed | MERGE-PIN-1 | Merged in #1324 |
| Follow-up: a later stage that could not start waits for the person | LATER-STAGE-REFUSED-4B | #1451 |
| Follow-up: a conflict at the merge gate goes back to the code stage | GATE-CONFLICT-4D | #1453 |
| Follow-up: Gaffer sends back or waits on GitHub's checks after the verify stage | DELIVERY-CHECKS-4 | #1454 |
| Follow-up: a merge GitHub keeps waiting can be sent back, and waits for the person after an hour | MERGE-WAIT-4D | #1460 |
| Follow-up: held merges do not stop new outcomes, and a merge made by hand is noticed at Ready to merge | HELD-MERGES-4D | #1463 |
| Follow-up: your own send-back tells the agent what GitHub holds against the work, and five other small faults | SMALL-FIXES-4 | #1465 |
| Checkpoint C supervised trial | CHECKPOINT-C-PLAN | Run on 22 and 27 December 2026 (CHECKPOINT-C-RESULTS). Targets met after fixes, one row not run: [results](checkpoint-c.md#results) |

Update this table in the pull request that lands a slice.

## Where the next session picks up

Written at the end of the session that landed 4A-2 to 4C-1b, and brought up to date by the session that landed 4C-1c to
4D-3 (20 December 2026). Read the progress table above first.

**Next slices, in order:**

1. ~~4C-1c~~ landed (ACCEPT-GATE-4C). The policy is in one function, `deliveryAgainst`, shared by `mergeGateHolds` and
   `acceptGateRefuses`. The person chose that a check still running does not block acceptance.
2. ~~4C-2a~~ landed (DELIVERY-POLICY-4C): `store.DeliveryPolicy` on each project, read by `deliveryAgainst` for every gate
   (Gaffer's verify included), edited under **Delivery policy** on the project. ~~4C-2b~~ landed (OVERRIDE-4C):
   `AllowOverride`, and a person-only override with its reason recorded on the decision. `policyFor` and `policyFacts`
   replace `deliveryAgainst`. The person chose that it covers only what it named and stops counting when the project stops
   allowing overrides. Gaffer and MCP never override, and nothing overrides a project whose policy cannot be read.
3. **4D** as planned below. ~~4D-1~~ landed (SEND-BACK-LIMIT-4D): every send-back is counted and logged, and past
   three only the person can send a pipeline back (a fixed limit, the person's choice). ~~4D-2~~ landed
   (GATE-SENDS-BACK-4D): a merge gate that finds the worker's to put right sends the pipeline back to its work stage,
   inside the limit. ~~4D-3~~ landed (ACCEPTANCE-KEPT-4D): the latest acceptance and its evidence survive the history
   trim. **Every planned slice of stage 4 has landed**, and checkpoint C's supervised trial has been run. What is
   left is its [open findings](checkpoint-c.md#findings).
4. **Follow-up:** the project's delivery policy held only pipelines with acceptance criteria. Holding the merge of a
   pipeline without criteria on its required checks was left out of 4C-2a by the person's choice (20 December 2026),
   and landed on 21 December 2026 at their choice (MERGE-CHECKS-NO-CRITERIA-4C): required checks only, and a failing
   one goes back to the person at Ready to merge. The merge stage's own instruction stays stricter than a relaxed
   policy, also by choice. ~~The 40-check cap~~ landed on 21 December 2026 at the person's choice (CHECK-CAP-4C, #1294): each
   gate's GitHub read names the project's required checks (at most 20, as a project names), and a machine with
   `inspect-required-v1` reports them ahead of its cap of 40. An older machine is asked as before and keeps today's
   wait, now with a note that the check may be past its cap. The cap stays 40, also their choice.

**Brought up to date on 21 December 2026**, by the session that landed 4D-3 to STAGE-COUNT-VERIFY-4C:

- The trial plan is written ([checkpoint-c.md](checkpoint-c.md), #1277), with a section on running it through a local Claude
  Code session where the person clicks every reet decision and Claude does the GitHub and machine steps (#1282). The person
  chose to run it themselves and has put it on hold. Do not start it, or Stage 5, without their word.
- Two follow-ups landed while the trial waits: the verify stage takes New Factory outcome's crew (VERIFY-CREW-4C, #1283)
  and the count under a pipeline's stages includes it (STAGE-COUNT-VERIFY-4C, #1284). A template or a pathway still places
  its own stages; the server adds their verify stage on the saved crew as before.
- **Every follow-up the person named has landed.** The 40-check cap (item 4 above) landed as CHECK-CAP-4C (#1294). MCP's "stop the worker" landed
  as STOP-WORKER-MCP-4B (#1291), at the person's choice (21 December 2026): `reet_stop_pipeline_worker` under a new
  account switch, **May stop Factory workers**, off by default, with `confirm` and a required `request_id`, allowed on
  YOLO, not offered to Gaffer. MCP's "check the machine" landed as CHECK-MACHINE-MCP-4B (#1289), at the person's choice (21 December 2026),
  and MCP's retry now refuses a launch reet is not sure started until it is checked, also their choice. Holding a criteria-less pipeline's merge on its required checks landed as
  MERGE-CHECKS-NO-CRITERIA-4C. Ask with
  `/anthropic-skills:askme`, with a recommendation, before starting anything new.
- While the trial waits, the person chose (21 December 2026) to fix one unstable test past its "fix by" date:
  `loading-workspace` was not unstable but failing on `main` and missing from CI's list. The workspace's loading shapes
  now match the live one, and the suite runs in CI (LOADING-WORKSPACE-FIX, #1298). Its first `main` run failed on a
  race the new boot-shell measurement opened; it now waits for the workspace's own skeleton (LOADING-WORKSPACE-WAIT, #1300).
  The next `main` run failed once in `gaffer-widget-ux`, a race in that test, fixed at the person's choice
  (GAFFER-WIDGET-SCOPE-WAIT, #1302). The other overdue lines in `flaky-tests.md` still have no cause found; ask before
  taking another.
- `native service (ubuntu-latest)` stalled once until its 25-minute limit on #1283, with no log kept; it passed when re-run
  and is in `docs/handoffs/flaky-tests.md`.

**Known gaps left open on purpose** (each named in its handoff entry):

- ~~MCP has no "stop the worker" tool (NOT-FOLLOWED-4B).~~ It is `reet_stop_pipeline_worker` (STOP-WORKER-MCP-4B,
  #1291), and "check the machine" is `reet_check_pipeline_launch` (CHECK-MACHINE-MCP-4B, #1289).
- ~~A check that never finishes keeps its pipeline's merge waiting, with no way out~~ (MERGE-GATE-NAMES-4C). It can be sent
  back, and after an hour it is under Waiting for you (MERGE-WAIT-4D).
- A named check can still be dropped by the machine's 12 KiB answer limit when the named checks alone (with long links)
  fill it; it then reads as not reported and the merge waits, without the cap note (CHECK-CAP-4C). Not seen with GitHub's
  links, which are short.
- A machine on an older reet keeps the cap: a named check past its first 40 waits, with a note to update reet there
  (CHECK-CAP-4C).
- ~~A pull request GitHub gives no head commit for was not held on its checks.~~ The merge now waits for one
  (CHECK-HEAD-4C, #1296, the person's choice, 21 December 2026). No machine is known to reach it: a machine too old to report
  that commit also does not report the folder's, and every gate already waits for that.

**Still the person's:** the real-user checks for 1A and 1B, stage 2's fourth item and checkpoint A stay open until there is
real evidence. On 21 December 2026 the person asked for Stage 5's local queue before the trial, and GitHub intake after it: continue in
[stage-5.md](stage-5.md). The parked branches `claude/great-mendel-qvee45-4a3` and `claude/great-mendel-qvee45-4a4` have landed. The session
could not delete them (the proxy refuses branch deletion), so the person deletes them.

**What this session learned:**

- The whole `internal/gaffer` package under `-race` takes longer here than Go's 10-minute default, because this container is
  slower than a CI runner, not because a test hangs. Run it locally in `-run` groups that cover what the slice touches, as CI
  splits it into two shards, and leave the whole package to CI.
- Amending a pull request's head cancels the runs on the old head, and their summary jobs ("test", "gaffer-settings",
  "terminal-browser") then report failure for that old commit. Only the current head's checks count.
- `terminal-phone` failed once on a resize after attach and passed on the next head; it is already in
  `docs/handoffs/flaky-tests.md`.
- Codex reviews a pull request when it is marked ready. Its findings have been worth checking: UNCERTAIN-LAUNCH-4B's race was
  one, and so was INDEPENDENT-VERIFY-4C's stale model. A stage's `Applied*` fields hold what its session is confirmed to be on
  only as of its last handover; the page's live values come from the terminal session row (`keepConfirmedChoice`). Anything
  that decides on a stage's model reads the stored stage, so check which of the two it sees.

## What existed when the plan was made (checked against `main` at e812e51)

Much of Stage 4 exists already. The plan reuses it and fills the gaps.

| Roadmap item | Exists | Gap |
| --- | --- | --- |
| Reconcile before retrying | Launches are recorded before they are sent; a lost answer is asked again under the same request id and the session is adopted (`outcome_runs.go`). Retry keeps a live session. | Only "did the session start" is checked. Nothing checks GitHub: a retried merge stage never looks at whether the PR is already merged. |
| Gates at acceptance and before merge | Acceptance re-reads the head from GitHub and refuses stale evidence (`DecideDelivery`). Evidence counts only at the current commit. | The pre-merge recheck (`acceptedStillStands`) reads the local commit only (`github=false`): no PR head, checks, open threads or changes requested. The browser merge approval has no request id. No project policy, no overrides. |
| Clear next action in Home | Waiting, failed, delivery and merge items. "Try again" on failures. | No uncertain, unavailable or retryable states. An uncertain launch shows as plain "Failed". "Started, but not followed" is filed under finished, not waiting. |
| Stopping supervision vs the worker | Done: stop following an outcome or a goal leaves the worker running; ending a session is separate. | Home does not say the worker is still running after supervision stops. |
| Route feedback back, bounded | Delivery send-back carries the failed criteria to the worker. The verify stage stops after 2 rounds. | Person and MCP send-backs have no cap. No escalation item listing what was tried. Failed checks reach the worker only if its own agent polls. |
| Ship gate fixture | Each failure is tested alone (`outcome_disconnect_test.go`, `outcome_delivery_test.go`, `outcome_gate_test.go`). | Nothing chains them. "Merges once" is measured as "merge launch asked once" because the fake has no PR that can be merged. |

## 4A · Never deliver twice or on stale evidence

The ship gate's safety half. No new UI.

1. **4A-1 A merge that already happened is not started again.** Before a merge stage launches, is retried or is taken up after
   a restart, read the PR from the machine; if it is merged, record the delivery and start nothing. Test: a fake PR that
   reports merged; retry and restart both launch nothing and leave one delivery.
2. **4A-2 The pre-merge gate reads GitHub.** `acceptedStillStands` reads with GitHub and also requires the PR head to equal the
   accepted commit, checks green, no open threads and no changes requested. On a mismatch the pipeline goes back to delivery
   review with the reason, as it does today for a changed commit. Test: head changed on GitHub after acceptance; a check
   failing after acceptance; a thread opened after acceptance.
3. **4A-3 Approving a merge twice records it once.** Give the browser merge approval a request id, as delivery decisions have.
   Test: a lost approval response replayed changes nothing more.
4. **4A-4 The ship gate fixture.** Give the test machine a PR that can be merged and counts merges. One test chains a controller
   restart, a worker disconnect, a failed check, a changed PR head and a lost approval response, and asserts one delivery,
   refused outdated evidence and one merge.

## 4B · A clear next action for every stuck item in Home

Reuses the attention model; web changes plus small read fields from the server.

1. **4B-1 Uncertain is not failed.** Show an uncertain launch as "Not sure it started" with "Check the machine" and never retry it
   on its own. Retry offered only once the record is reconciled.
2. **4B-2 Supervision stopped, worker still running.** File "Started, but not followed" under waiting, say the worker is still
   running, and offer "Follow again" and "Stop the worker" as separate actions.
3. **4B-3 Unavailable and retryable.** A machine that is offline shows "Waiting for <machine>" with no retry button; a failure that
   can be retried says why and offers "Try again".

Browser suites: home-waiting, factory-controller, compact-work-items, attention-contract; 390 px and desktop, light and dark.

## 4C · One project delivery policy

1. **4C-1 Policy enforced.** One policy per project, applied at acceptance and again in the 4A-2 gate. The fields are required
   checks, no open review threads, no changes requested, and review independence (the agent that did the work cannot accept it).
   Human approval stays required by default. The gate explains each missing check or stale piece of evidence by name. Split in
   three, each enforcing the defaults below, so that 4C-2 only has to store and edit them:
   - **4C-1a Independent verify.** Gaffer accepts only a verify stage that ran on another agent or model than the work.
   - **4C-1b The merge gate names everything.** Every failing check, open thread and change request is named, not only the first;
     a check still running holds the merge until it finishes instead of sending the delivery back.
   - **4C-1c The same gate at acceptance.** A person or an MCP connection accepting a delivery is held to the same policy.
2. **4C-2 Edit and override.** Edit the policy on the project page. A person can override a failed gate only where the policy
   permits it, and the override is recorded with its reason. Gaffer and MCP can never override.

The defaults are the person's decision: ask before 4C starts, with a recommendation.

Defaults the person chose (20 December 2026), for a project that has not changed its policy:

- Required checks: every check reported on the pull request's head passes (a skipped check counts as passing).
- Open review threads, changes requested and review independence all block the merge.
- Overrides are off. A project can allow a person to override a failed gate, each override recorded with its reason. Gaffer and
  MCP never override.
- Human merge approval stays required.
- Review independence is judged by agent and model: Gaffer accepts only when the verify stage ran on another agent, or another
  model of the same agent, than every stage that worked on the delivery; otherwise the acceptance is the person's. The person
  and an MCP connection allowed to decide deliveries decide as before.
- The verify stage takes the crew's heavy tier (it took standard, the same as code), so a crew whose heavy and standard
  workers differ gets an independent verify by default.

## 4D · Feedback goes back to the worker, within a limit

1. **4D-1 One limit on send-backs.** Count every send-back (person, MCP, verify, failed gate) per pipeline. When the limit is
   reached, stop and raise one attention item with the reason, each attempted fix and the choices.
2. **4D-2 A failed gate tells the worker.** When the 4A-2 gate finds a failing check or an open thread, send the pipeline back
   with that reason (the existing send-back), inside the 4D-1 limit. No new server-side CI watcher.
3. **4D-3 Evidence outlives the session.** Keep an accepted decision and its evidence when the history is trimmed (today only the
   last 20 decisions are kept), so a replay or an audit after the session ends still finds it.

## Checkpoint C (Stage 4's ship gate)

- The 4A-4 fixture passes in CI.
- **A supervised trial on a disposable repository** before unattended work is switched on. This needs a real machine, a real
  agent and a real GitHub repository, so it needs the person's authorisation. Run on 22 and 27 December 2026:
  [results](checkpoint-c.md#results).

## Boundaries

- No continuous scheduling (Stage 5), new integrations or cost work (Stage 6).
- No microVM changes expected: merges and PR reads happen on the worker's machine through the existing inspector. If a slice
  touches VM code, the PR will say so.
- Fixtures only. No real provider calls. Prompts are never sent automatically.
- Real-world checks from Stages 1 and 2 and checkpoint A stay open.
