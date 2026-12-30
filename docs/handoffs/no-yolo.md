# Handoff: "No YOLO in this project", then the next roadmap slice

**Done.** Both pull requests merged (#1447, #1448). The live handoff is [next-slice.md](next-slice.md); the two candidates in
section 5 here are still unbuilt.

Written 28 December 2026 for the session that takes over. Nothing in it is built yet. Everything needed is in this file. Check anything here against the code before relying on it: line numbers are from `2cdd415c`.

## 1. What the owner asked for

1. Build **"No YOLO in this project"** in two pull requests, the server rule first and the page second.
2. Merge both when they are green, and verify main. What may be merged is for the owner to say in the session that does the work; this
   file grants nothing.
3. Then plan the next roadmap slice. Plan only; the owner chooses before anything is built.

## 2. State at the handover

- **Main** is at `f4607d21c50bf2edf43a7c0654e71189eadeff3b`, #1445, merged. **Start from there or later.** The commit before it,
  `58d2d33`, never published its binary release, because of a real bug in the waiting-time figures that #1445 fixes.
- **The old session keeps the check of main at `f4607d2`** (binary release and image) and tells the owner which version dev.reet.sh can
  take. Do not repeat that work.
- **No code for No YOLO exists yet.** Only the plan below.
- dev.reet.sh was last seen at `0a997e2`.
- #1393 ("Leave microVM projects out of start choices") is open and is not ours. Look at it before touching the same files.

Merged just before: #1443 (`0a997e27`, "Where agents may work": a worktree) and #1444 (`58d2d33e`, "Only in a microVM"). They are the
closest patterns; read both with `git show`.

## 3. Decisions the owner has made on No YOLO

- **Work already on YOLO when it is turned on:** the running agent finishes what it is doing. Its next stage or reconnect on YOLO is refused
  with the reason, and Ask me is offered.
- **Only reet's YOLO.** Codex's own "Let Codex decide" stays allowed, and the form and docs say so. The name is "No YOLO in this project".

Defaults told to the owner, who has not objected:

- A chat already on YOLO can go on taking messages until it stops.
- After reet restarts on a machine, that chat carries on by itself on Ask me, with a notice saying why.
- Moving a YOLO session between chat and terminal is refused, because that starts the agent again.
- Not covered, and the docs must say so: a separate copy of the repository made by hand, and YOLO flags typed in a terminal.

Ask the owner only about something new that is theirs to decide, one question at a time with a recommendation.

## 4. Rules of work

- British spelling, plain words, no em dashes in UI copy. Short, plain messages to the owner. Read AGENTS.md, CONTRIBUTING.md and
  docs/handoffs/flaky-tests.md first.
- One pull request per slice, from the branch the session is given. GitHub deletes the branch on merge; push it again from the latest main.
- Each pull request: a regression test shown to fail without the change (`go test -overlay`), a handoff entry in `docs/handoffs/log/`, a
  changelog fragment in `changelog.d/` if a person would notice, docs and roadmap kept true, the body mirroring
  `.github/PULL_REQUEST_TEMPLATE.md`, and microVM impact stated. A server-only first pull request must not announce a setting that people cannot
  reach yet.
- Before pushing a change near the merge gate, run `TestAPipelineWithoutCriteriaNeverStopsForADeliveryReview` and
  `TestAPullRequestMergedAtAnEarlierCommitDoesNotStopTheMerge`.
- Open as a draft, mark it ready (Codex reviews then, once), subscribe. Codex worked again on #1445 after a pause for its allowance. If it
  declines, use an independent reviewer: give it the diff and questions, not your conclusions. Check every finding against the code, fix or answer
  it, resolve the thread.
- Merge when every check on the current head is green and the state is `clean`: squash, with `sha` set to the full head. Then verify main,
  the binary release and the image included (the image takes about 45 minutes).
- A push cancels the older commit's checks, and its summary checks then go red with "cancelled" in the log. That is not a failure.
- Never weaken, skip, retry or lengthen a test to get green. One re-run of a job at most, after recording it in flaky-tests.md and asking.
- No real provider costs, production credentials or deploys. Fixtures only; never send prompts to agents automatically.
- Never silently weaken permissions, isolation, approvals or the settings a person chose. A merge never goes ahead on a required check that was
  not reported.
- Do not merge other people's pull requests or force-push over their work. MicroVM work belongs to others: touch it only where needed and say so.
- The dev.reet.sh tools are for reading only. The owner clicks every reet decision. Do not invent research or trial results.
- Read the repository's memory notes that bear on the task, among them the one on microVM reference work.

Practical:

- `npm ci` in `web/` and `mcp/` first. `npm run build` deletes the tracked `web/dist/.gitkeep`: `git checkout web/dist/.gitkeep` afterwards.
- Browser suites: `cd web && npm run build`, `npx vite preview --host 127.0.0.1 --port N --strictPort`, then
  `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH=/opt/pw-browsers/chromium REET_UI_URL=http://127.0.0.1:N node tests/<name>.e2e.mjs`. Stop the preview by its PID.
- Known and not ours: `factory-controller` fails at line 133 on main and is not in CI; `terminal-focus` fails at line 192 locally;
  `gaffer-factory` can stall when run beside others.
- Long Go suites: run `./internal/gaffer`, `./internal/api`, `./internal/store` and the rest as separate background commands.
- GitHub through `gh api` REST only. Ready: `POST pulls/N/ccr/ready_for_review`. Threads: `GET pulls/N/ccr/review_threads`. Resolve:
  `POST pulls/N/ccr/comments/ID/resolve`.

A script that merges once every check is over, none failed and the state is clean (run it in the background a few minutes after a push, so
that all the checks exist):

```bash
# merges PR $1 at head $2 with title $3 once every check is over, none failed and it is clean
R=repos/eyupio/reet.sh
for i in $(seq 300); do o=$(gh api "$R/commits/$2/check-runs?per_page=100" --jq '"\([.check_runs[]|select(.status!="completed")]|length) \([.check_runs[]|select(.status=="completed" and .conclusion!="success" and .conclusion!="skipped" and .conclusion!="neutral")]|length)"')
[ "${o#* }" != 0 ] && { echo "a check failed: $o"; exit 1; }; [ "$o" = "0 0" ] && break; sleep 20; done
sleep 5; m=$(gh api $R/pulls/$1 --jq '"\(.mergeable_state) \(.head.sha)"'); echo "$m"; [ "$m" = "clean $2" ] || exit 1
gh api -X PUT $R/pulls/$1/merge -f merge_method=squash -f sha=$2 -f commit_title="$3 (#$1)" --jq '"\(.merged) \(.sha)"'
```

## 5. After both have merged: plan the next slice

Read `docs/roadmap.md`, `docs/handoffs/stage-4.md` and `stage-5.md` again, then give the owner the realistic options with a recommendation. No YOLO finishes the part of stage 3B on mandatory approval rules, so update that status. Some stage 3 and 4 boxes are left unticked on
purpose: they wait for real evidence. The supervised backlog (`docs/handoffs/backlog-trial.md`) is the owner's to run.

Two candidates were scoped on 28 December at `58d2d33`, and the owner put them behind No YOLO:

### Hold new Factory work on one machine

**Value.** You could stop one machine taking new pipelines or stages (before a reboot, or while you need it yourself) and the other machines would carry on. Agents already at work finish, and queued work keeps its place. Today you can only pause the whole account, or stop each waiting pipeline by hand.

Not already built, and worth building if more than one machine is in real use. It covers the 'draining' part of roadmap stage 5 item 3 (docs/roadmap.md:105). With one machine, Pause queue already does the job.

**Missing.**
- A stored hold per machine, separate from sync 'paused'. Simplest: a sync_agents column (e.g. factory_held) through the additive column list at store_sync_control.go:~98-115. It then goes when the machine is removed.
- A third case in queueHeld, after the account pause and before 'away', keyed on the outcome's host machine (o.AgentID). A pipeline in its own microVM is then held with its host. If o.AgentID is itself a VM, check its parent_id too.
- A note such as 'Held: you hold new Factory work on <host>. This starts by itself after you let it start again.'
- Two actions on the existing machine-control route (hold / let start), an audit event, and wakeOutcomes on release. Without the wake, waiting work is looked at again in about ten seconds.
- Web: a switch in the machine's settings, a label on the machine card, a Factory notice naming held machines with a release button, and a 'Held on <host>' chip. The chip reads a field, not the note's text.
- A held machine that is also away should say it is held, because reconnecting will not start the work. factoryList.ts:113-125 would say 'Waiting for <host>' unless changed.
- Fixture tests. The existing starter and queue tests (outcome_queue_test.go, outcome_queue_gate_test.go) cover this shape. Cases: two machines with one held and the other draining; next stage held; merge held; microVM not made; restart; release starts each pipeline once; an unsure launch is still checked; account pause and machine hold are independent; sync pause does not hold work.

**Risks.**
- Two pauses on one machine page. 'Pause sync' and this must have clearly different names. Reusing the paused column would be a bug: holding work would stop updates, scans and offline alerts, and machines that are sync-paused today would stop their pipelines on upgrade.
- 'Hold' could be read as 'stop'. Agents at work carry on, so the machine is not safe to reboot until they finish. The page should say how many are still working there.
- A launch already past takePlace when the hold is pressed still starts, as with the account pause. Say so, or serialise the write on placeMu.
- An unsure launch must still be checked while held, or a second session could start. Keeping the hold inside queueHeld preserves this.
- An outcome cannot move to another machine, so held work waits as long as the hold lasts. 'The others carry on' means their own pipelines. Held work is not handed to them.
- A forgotten hold looks like a stuck queue, so it must show on the Factory page as well as on Machines.
- Low engine risk: one branch in an existing gate, no new pipeline place. Most of the pull request is UI and tests.

**Decisions for the owner.**
- Name: recommend 'Hold new Factory work' on the machine, kept separate from 'Pause sync'. Should 'Pause sync' stay worded as it is?
- Scope: only Factory pipelines and stages (recommended, matches Pause queue), or also sessions a person, MCP or a project run starts on that machine?
- A new outcome for a held machine: accept it and let it wait, with a warning (recommended, as the account pause does), or refuse it?
- Merge stages: held too (recommended, same as the account pause), or allowed because they are nearly finished?
- Ends by itself? Recommend no: it stays until the person releases it, like Pause queue. A timed hold would be extra.
- MCP and Gaffer: read-only for now (recommended), or may an agent hold and release a machine? If yes, do the account pause in the same change.

**Blocked by.** Nothing technical: it can be built and tested on fixtures, with no agents, costs or credentials.

One ordering question for the owner. The roadmap puts draining 'after the single-machine trial' (docs/roadmap.md:105), and the supervised backlog in docs/handoffs/backlog-trial.md is still marked 'not run'. Plan-aware waiting was brought forward by the owner's own choice on 28 December 2026, so this needs the same word from them.

Not checked: no tests were run, the backup and restore path for a new column was not traced, and the CLI was searched but not read command by command.

### Show labelled GitHub issues from several projects at once

**Value.** Not built: today it is one project for the whole account, not one after another. It is worth building if you work in more than one repository. To see another repository's issues now, you must clear the first project's label and set the second's. The single-project limit was deliberate ("one project for the whole account at first", docs/handoffs/stage-5.md:59-81), so this lifts a known limit. The rules stay the same: nothing starts until you press Start, reet writes nothing on an issue, and one issue has one outcome. No demand is recorded in the docs I read, and the roadmap says to expand on evidence (docs/roadmap.md, stage 5 item 3).

**Missing.**
1. **Store:** remove the account-wide refusal and return all of an account's labelled projects. Replace it with a rule for two projects on the same repository (see risks).
2. **Worker:** ask each machine for one thing at a time. A machine has one issue slot per connection and answers "busy" to a second request (internal/terminalagent/conn_repo.go:86-96, conn.go:247-253). Today's four-at-a-time loop would therefore give false "already reading issues" warnings for two projects on one machine. A lock per account and machine around `askIssues` also covers Start pressed during a read. No machine update is needed.
3. **HTTP:** return a list of project views. Look up the project for "read one issue" by project ID or repository, scoped to the account, instead of "the one project".
4. **Web:** one GitHub issues section with a group per project, each with its own problem, read time and hidden issues. Start and Hide must use that group's repository. The section count is the total, and the project scope filters groups. Pipeline detail must look for "issue changed" in every group.
5. **Copy:** remove "One project can show issues at a time" from the project dialog, and the matching line in docs/factory.md:630.
6. **Tests, all on fixtures:**
   - Rewrite `TestOneProjectShowsGitHubIssues`, which asserts the limit.
   - Two projects on one machine give no false busy warning; one offline machine does not hide the other's issues.
   - Issue #7 in two repositories stays separate for start, hide and "changed".
   - One account cannot read another's project.
   - Extend web/tests/factory-issues.e2e.mjs at 390 px and desktop, light and dark.

**Risks.**
- **Two projects on one repository** (for example, clones on two machines) is the main trap. Each save marks the whole repository's rows unlisted, then writes its own label (`SaveGitHubIssuesFor`). With different labels the two lists would wipe each other every two minutes. A check on save is not enough, because a project's GitHub remote can be learned later; the read must guard against it too.
- **Same issue number in two repositories:** the current list keys and button labels use the number alone. Start or Hide must never act on the wrong repository.
- **Slow or stuck machine:** a round waits for every project, and one call can take 40 seconds. Many projects on one slow machine would delay the next round for everyone, other accounts included. An account can have 100 projects, so this needs a cap or a bounded wait.
- **GitHub usage:** each labelled project adds at least one `gh` call every two minutes on that machine's sign-in, plus reads for started issues that are no longer in the list.
- **Open tabs during an upgrade:** changing `issues` from an object to a list could break a page loaded before it. Use a new field name or tolerate both.
- **Rollback:** an older server assumes one labelled project and would show an arbitrary one. Nothing is lost.

**Decisions for the owner.**
- Do you want this now, or only once you have a second repository with issues to work through? The roadmap says to expand on evidence.
- When two projects point at the same repository, may only one show its issues? Recommended: yes, and the other says which project has it. Allowing both needs a change to the table's key and a choice of machine at Start.
- Should the page group issues by project, or mix them in one list by last update? Recommended: grouped, so each project's read problem sits beside its own issues.
- Should there be a limit on projects that show issues? Recommended: a small cap, such as 10, to bound the machine and GitHub calls.

**Blocked by.** Nothing technical blocks it. Stage 5B is merged, its one real issue has been run (ISSUES-REAL-5B), and this can be tested on the existing fake machine and GitHub fixtures. The same-repository rule should be settled first, because it decides whether the table changes. The supervised backlog is still marked "not run" (docs/handoffs/backlog-trial.md) and stays Stage 5's open gate; whether this should wait for it is an ordering choice.


Smaller things noticed and left alone:

- `docs/structured-sessions.md:718` says a restart checks the account's YOLO setting. Today only the machine's own switch is checked.
- `gaffer_outcomes.go:487` checks the account setting only for stage mode `yolo`, not for "Follow the run". The broker still refuses the launch.

---

# Appendix A. The plan for No YOLO

**The amendments at the end of this appendix win over the plan's own text.** They settle the problems in Appendix B.

### Plan: "No YOLO in this project"

Checked by reading the code at `2cdd415c`. Nothing was changed and no tests were run. Line numbers are from that commit.

#### 1. Design in short

**One rule, in the store. One gate, in the broker, beside the account's YOLO check.**

- Rule: `Store.NoYoloProjectFor(uid, agent, projectID, dir) (*FolderProject, error)`.
- Gate: a broker helper asked wherever a YOLO process is about to start or YOLO is turned on.

The isolation pattern (rule in `internal/api`, asked in `resolveSessionStart`, the start gate and the reattach hook) is not copied, because the broker is a better home here:

- `checkCreate` (`broker.go:1195`) is passed by every new session. Its YOLO block (1200-1213) already has the exemption we need for a recorded request.
- `SetChatYolo`, `reattachChat` and `switchReady` each have a YOLO check already, and the broker has the store. No new hooks are needed.
- `CheckCreate` is what `planBrowserStart` and `askFirst` call, so they get the rule too.
- Gaffer already has the store, so it can ask the same rule by `o.ProjectID`.

`resolveSessionStart`, `startUnlessRemoving`, `OnChatReattach` and `CheckLaunch` do not change.

**Three corrections to the map**

1. **The machine-side restart (route T) can be closed on the server.**
   - The connector makes a new `AgentInstanceID` for each process (`internal/scan/agent.go:599`), and the controller stores the last one (`BeginRemoteConnectionFor`, `store_terminal.go:278`).
   - A changed id means every chat there was restarted. The same id means the connection only dropped.
   - A restored chat starts idle and does nothing until its next prompt, and every such prompt goes through `promptChat`. No protocol change is needed.
2. **GitHub clones in a microVM can be linked without a new column.** Match the VM's parent machine and the repository. This also covers VMs made before the upgrade.
3. **"Follow the run" on a YOLO run** (`SetStageMode` with mode `""`) can turn YOLO on. The project check must cover it.

#### 2. Storage

**`folder_projects.no_yolo INTEGER NOT NULL DEFAULT 0`** in `store_folder_projects.go`: struct field `NoYolo`, `CREATE TABLE`, the `ALTER` loop near `isolation` (331-361), `folderColumns` (575), `folderDest` (580), `INSERT` (670), `UPDATE` (748).

- `PatchFolderProjectFor` gains `setsNoYolo bool` after `setsIsolation`. When false it keeps `cur.NoYolo`, read in the same transaction. There are few callers; update them all.
- In `normalizeFolderWith`: `if p.NoYolo { p.DefaultYolo = false }`. It runs inside the transaction for create and edit, so two concurrent edits cannot combine.
- A move to another folder or machine keeps the setting.

**`terminal_sessions.yolo_recheck INTEGER NOT NULL DEFAULT 0`** in the column list of `migrateTerminal` (`store_terminal.go:46`). Add it to `terminalSessionCols` and the scan as `YoloRecheck bool json:"-"`.

- `BeginRemoteConnectionFor`: read the old `instance_id` beside `generation`. If there was one and it differs, in the same transaction run `UPDATE terminal_sessions SET yolo_recheck=1 WHERE user_id=? AND agent_id=? AND yolo=1`. No state filter: a mark on a session that did not restart only causes one extra check.
- `SetTerminalYoloFor` also sets `yolo_recheck=0`. Add `ClearYoloRecheckFor` for a chat that is still allowed.

There is no `REET_*` setting, so nothing goes in the backup checklist.

#### 3. The rule: `internal/store/store_no_yolo.go`

First split the folder half out of `isolatedProjectAt` (`isolation_required.go:101-145`), with no change in behaviour:

```go
// WorkPlace is where an agent given dir would work: that folder, and for one of reet's worktrees what it was made from.
type WorkPlace struct { Worktree, home bool; folders []string; repo string }
func (s *Store) WorkPlaceFor(uid int64, agent, dir string) (WorkPlace, error)
func (w WorkPlace) In(p FolderProject) bool
```

`isolatedProjectAt` keeps its own list, its microVM exemption and its worktree skip, and calls these two. `homeShaped` moves with them.

`NoYoloProjectFor(uid, agent, projectID, dir)`:

1. Read the account's `no_yolo=1` projects on every machine. None: return nil.
2. Return a rule project if `rule.ID == projectID`, or if `rule.Host == agent` and the place is in it. Nested projects, home and worktrees come with `In`.
3. Read `parent_id` from `sync_agents` for this agent, returning any error. No row, or an empty parent, returns nil. **Do not use `vmHostOf`: it drops its error.**
4. On a microVM, for each project saved on it, find its sources. A source is the project named by `CopiedFrom`, or a project on the parent machine with the same non-empty `Repo()` (`EqualFold`). Ask the rule again for the source's host, id and folder. This ignores `dir`: an agent anywhere in that VM can reach the copy.

**Copies are looked up live, not given their own flag.** Turning the setting on reaches VMs that already exist, turning it off releases them, and `saveCloned` does not change. If the original project is removed from reet, its rule goes too.

Consequence to confirm with the owner: a microVM made by typing the repository's name is also covered, if a No YOLO project on that same machine has that repository.

#### 4. The gate: `internal/terminalbroker/project_yolo.go`

```go
// ProjectNoYoloError refuses YOLO in a project that does not allow it. Nothing was sent.
// Unread: the setting could not be read.
type ProjectNoYoloError struct { Sentence string; Unread bool }

func (b *Broker) CheckProjectYolo(uid int64, agent, projectID, dir string, with []terminalproto.WithDir) error
func (b *Broker) sessionYoloRefusal(uid int64, s store.TerminalSession, then string) error
```

- `CheckProjectYolo` asks for `dir` with the project id, then for each `with` folder, `reference` ones included.
- `sessionYoloRefusal` uses the row's `AgentID`, `ProjectID` and `Dir`, plus the extra folders from `TerminalCreateFor`. If that create cannot be read, it refuses as unread.

| Where | Change |
|---|---|
| `checkCreate`, `broker.go:1206` | After the account check, inside the `ErrRemoteNotFound` case only, call `CheckProjectYolo`. A recorded request is still answered. |
| `SetChatYolo`, `chat.go:1579` | Inside `if yolo`. Turning off never reads the setting. |
| `reattachChat`, `chat_reattach.go:142` | When `s.Yolo`, after the account check. |
| `switchReady`, `session_mode.go:301` | When `s.Yolo`, **in both directions**: each starts a new agent process, and nothing has been stopped yet. Do not gate the late adoptions; they only record what the machine did. |
| `promptChat`, `chat.go:1331` | When `s.Yolo && s.YoloRecheck`, before anything is echoed or sent. See below. |

**Recheck in `promptChat`:**

- Account and project still allow YOLO: clear the mark and send.
- Either forbids it: call `SetChatYolo(false)`, which is audited, publish the notice, then send on Ask me.
- The setting is unread, or the switch fails: return the error and send nothing.
- Add the new error to `neverSent` (`chat_queue.go:409`), so a queued message fails with its reason and can be retried.

Checking the account here also makes `docs/structured-sessions.md:718` true. Today only the machine's own switch is checked on a restart.

**HTTP mapping.** One helper shaped like `machineLocked`, called at the top of `terminalCreateError` and `terminalChatError`. The mode and reattach mappers already fall through to the chat one. It answers 409, field `yolo`, with code `project_no_yolo` or `project_no_yolo_unread`. `createFailureOf`, and so Factory's launch refusal, reads its sentence from there.

#### 5. Every route

| Route | What happens |
|---|---|
| Start, continue, resume, extra projects, start in an existing VM | `checkCreate` refuses. |
| Held start on a machine or running VM | Refused at planning through `CheckCreate`. |
| Held start in a sleeping VM | Planning uses `CheckLaunch`, so the VM wakes, then `askFirst` asks "Start, asking me first". Same as the account setting today. |
| Start in a new microVM for a saved project | In `planBrowserStart`, after `checkClone`: if `launch.Yolo && job.like.ID != ""`, call `CheckProjectYolo` on `job.like`. Refused before a VM is made. |
| New microVM by repository name, or the setting turned on while a VM is made | `askFirst` (`start_end.go:179`): recognise `ProjectNoYoloError` when it is not `Unread`. The existing pause offers to go on without YOLO. An unread one fails at the create. |
| Try again or change a failed start | Same planning. An unanswered create sent again is answered if it was recorded. |
| Backlog start | Refused through `terminalCreate`. `ReleaseSessionDraftFor` already frees the item for editing. Saving a YOLO plan stays allowed. |
| Several projects | `selectionRunStart`: when `in.Yolo` and not a replay, check every project before the run is saved, and refuse the whole start. Not found stays the store's own refusal. **Any other read error refuses; do not copy the `continue` in `selectionIsolation`.** |
| One project of a run, its retry, controller restart | `checkCreate`. Two new codes in `projectrun.classify`, both definite (`true`), since the request was just found unrecorded. Add both to `runMemberSentences`. |
| New outcome, dry run, template, issue, work order | `planOutcome` beside the YOLO check at 769, which is after the replay answer. |
| Add pipelines | `addPipelinesOnce` beside 366, when `current.Yolo`. |
| Put an outcome on YOLO, or say yes to an agent's request | `SetOutcomeYolo`, before the write, only when `on`. |
| Agent asks for YOLO (MCP) | `RequestOutcomeApproval` refuses first with a `SteeringRefused`. |
| One stage's mode | `SetStageMode`: read the rule **before** the write callback (the database has one connection), and only when the mode is not `ask`. Refuse inside the callback when `!before && after`. |
| Every Factory stage launch | `runOutcomeSession`: see below. |
| Restart a stuck stage, switch worker, automatic backup | `RestartPipelineStage`, `recoverPipelineWorker` and `rebalanceStopped` end a live session first. Check when `stageYolo` is true, before anything is ended. The automatic path skips the stage and leaves it for the person. |
| Send a pipeline back | `sendPipelineBack`: when a person or MCP asks and the target stage would run on YOLO, refuse before the write. Automatic send-backs are recorded, then stop at the launch check. |
| Move on, approve a merge, merge by itself | No change. The next stage meets the launch check. |
| Turn on YOLO in a live chat, reconnect, chat to TUI and back | The broker gate. |
| Machine restarts and brings chats back | Mark, then recheck at the next prompt. |
| MCP `reet_start_agent_session`, Gaffer's starts, old saved Projects | Never on YOLO. Keep one test that they still start. |
| Messages to a running agent, `Let Codex decide`, plain terminals | No change; stated as not covered. |

**`runOutcomeSession` (`outcome_runs.go:1973`).** Straight after `waitsForAnother`, before a place is taken or a VM made. Check `o.AgentID, o.ProjectID, o.Dir` when `pieceYolo(o, item)` is true and both `SessionID` and `UnsureRequest` are empty. On refusal set `failed` at stage 0 and `unfollowed` later, and clear `MergeApproved` on a merge stage, as the refusal path near 2440 does. A launch in flight is still taken up. If it turns out never to have been sent, `checkCreate` refuses it.

Gaffer uses one helper, `s.noYolo(uid, o, then) error`, which reads the store rule and adds the ending.

#### 6. Project API

- `folderProjectInput.NoYolo *bool json:"noYolo"`, set in `apply`, shown in `folderProjectView`. Allowed on any project: plain folders and microVM projects too.
- Conflict with `defaultYolo`, checked in both handlers on the merged project:
  - `noYolo: true` alone clears a stored `defaultYolo`; the reply shows it.
  - `defaultYolo: true` while the setting is on, or both sent as true, is 422 `yolo_conflict` on `defaultYolo`.
- Audit `noYolo` on `project-add` when on, and on `project-update` when it changes either way.
- In `mcp_tools.json` and `mcp/src/server.ts`, change "The account must also allow YOLO." to "The account and the project must also allow YOLO."

#### 7. Sentences

"Site" stands for the project's name.

| Case | Sentence |
|---|---|
| Start | Site does not allow YOLO. Start on Ask me instead. |
| Extra project | Site does not allow YOLO. Start on Ask me, or leave it out of this session. |
| Several projects | Site does not allow YOLO, so nothing was started. Choose Ask me, or leave it out. |
| One project of a run | This project does not allow YOLO. Start a new session in it on Ask me. |
| Turn on in a chat | Site does not allow YOLO. This chat stays on Ask me. |
| Reconnect | Site does not allow YOLO, and this chat was on it. Continue it on Ask me as a new session. |
| Chat to TUI | Site does not allow YOLO. Choose Ask me for this chat, then switch. |
| TUI to chat | Site does not allow YOLO. End this session, then continue it on Ask me. |
| Notice after a machine restart | reet restarted on this machine, and Site does not allow YOLO. This chat now asks you first. |
| Same, when the account forbids it | reet restarted on this machine, and your account does not allow YOLO. This chat now asks you first. |
| New outcome or template | Site does not allow YOLO. Choose Ask me under Approvals. |
| Add pipelines | Site does not allow YOLO, and this run is on it. Put the run on Ask me, then add them. |
| Put a run or stage on YOLO | Site does not allow YOLO. Nothing was changed. |
| Agent's request | Site does not allow YOLO. Nothing was asked. |
| Stage 1 refused | Not started: Site does not allow YOLO. Set this stage to Ask me, then try again. |
| Later stage refused | The Build stage was not started: Site does not allow YOLO. Set this stage to Ask me, then try again. |
| Restart, switch worker, send back | Site does not allow YOLO, and this stage would start again on it. Nothing was changed. Set the stage to Ask me first. |
| Unread, start | reet could not read whether this project allows YOLO, so nothing was started. Try again. |
| Unread, any other | reet could not read whether this project allows YOLO, so nothing was changed. Try again. |
| Unread, message after a restart | reet could not read whether this project allows YOLO, so your message was not sent. Try again. |
| Default conflict | This project does not allow YOLO, so its sessions cannot open with it. Choose Ask me under Approvals. |

For a pipeline with no stages, replace "Set this stage to Ask me" with "Put this run on Ask me".

#### 8. Page

**Project form** (`AddProjectDialog.svelte`): a checkbox after **Where agents may work**, on Add and Edit, not tied to `isRepo`. Thread it through the state, `Mine`, both saves, `fields`, `fill`, reload, `mineLines` and the field-to-control map.

- Label: **No YOLO in this project**
- Hint: "No agent starts or continues on reet's YOLO here, in its worktrees and microVMs too. An agent already on YOLO carries on until it stops; its next stage or reconnect on YOLO is refused. Codex's own Let Codex decide mode, and an agent you start by hand in a terminal, are not covered."
- When ticked: set Approvals to Ask me, disable its YOLO option, and show "Off while No YOLO in this project is on."

**Shared helper** `yoloRule(project)` beside `isolationRule` in `vmHost.ts`: "Site does not allow YOLO." or `''`. Keep it out of `terminal/api.ts`, which may import only `./inflight`.

| Place | Change |
|---|---|
| `launchBar.ts` | Add `noYolo` to `LaunchProject`; `approvalsFor` returns `ask` if any project has it; one failing gate in `yoloGates`. |
| `LaunchBar.svelte`, `StartAgentDialog.svelte` | One more case in `yoloWhy`. The dialog includes the extra projects (`withChosen`). |
| `GafferOutcome.svelte` | A failing gate for `project ?? ghKnown`; the disabled control and reset follow. |
| `SessionComposer.svelte`, `SessionBoard.svelte` | Composer: YOLO disabled with the reason, saved as false. Board, in `startReason`: "Site does not allow YOLO. Open this item and choose Ask me." Applies to microVM items; skips items with `preparedPrompt`. |
| `Factory.svelte` | One case in `yoloFor` (`why` and `canTurnOn`). This also stops `setYolo` taking control back before a refusal. |
| `PipelineDetail.svelte` | Hide "Switch to YOLO…" on an approval when `helpers.yoloWhy(record)` is set; disable Approve YOLO with the reason. Decline stays. |
| `AddPipelines.svelte` | Take the reason as a blocker. |
| `StagePanel.svelte`, `StageGlance.svelte` | New `noYolo` prop: disable YOLO, and disable "Follow the run" or "Run mode" when the run is on YOLO. In StageGlance show Ask me when the stage follows a YOLO run. |
| `SessionScreen.svelte`, `SessionHoverCard.svelte` | Session page: a failing gate in `switchGates`. Hover card (rule passed through `InFlight`): disable only turning on. **Ask me always stays.** |
| Codes | `agentLaunch.ts`: `RUN_SENTENCES`, pass-through, `REFUSED_CODES`. `starts.ts`: both codes in `SERVER_WORDS`, only `project_no_yolo` in `NEEDS_CHANGE`. **Not** `RUN_REFUSALS`, which would lose the project's name. |

**The two "continue on Ask me" offers**

- **Stopped chat.** Add `project_no_yolo` to `FINAL_REATTACH_REFUSALS` and `offersContinueAfterReattach`. In `ChatPane.svelte` label the button **Continue on Ask me** for that code. It runs the existing Continue with history, which never carries YOLO. No new reconnect mode is needed. The unread code stays retryable.
- **Refused Factory stage.** A **Continue on Ask me** button, shown when the project has the setting, the stage is on YOLO, the pipeline is `failed` or `unfollowed`, and no launch is uncertain. It calls `setGafferStageMode` (`'ask'` if the run is on YOLO, else `''`), then `retryGafferPipeline` with the returned revision. With no stages, it turns the run's YOLO off instead. On a merge stage of a YOLO run add: "The merge then waits for you."

The page cannot see the rule for a session with no project id or a project on a microVM. There the control stays on and the server's sentence is shown.

#### 9. Tests

**Store**
- Default off after migrating an old table; an edit that omits the setting keeps it; it clears `defaultYolo`, also under two concurrent edits; a move keeps it.
- The rule: the folder and one inside it, nested projects, home, a worktree (known, unknown, linked), another machine, a project id whose folder moved, a VM copy, a VM GitHub clone, a VM older than the setting, an unrelated VM, an unread table.
- A changed instance id marks YOLO rows; the same id marks none.
- `TestTheStricterOfTwoNestedProjectsIsKept` and the other isolation tests pass unchanged after the split.

**Broker**
- Create refused and nothing reserved; Ask me allowed; a recorded request still answered; an extra folder refused.
- Turn on refused, turn off works with the setting unreadable; reconnect refused; mode switch refused both ways with nothing sent to the machine.
- After a restart: the first prompt switches to Ask me before the prompt is sent; a failed switch sends nothing; an allowed chat stays on YOLO; a dropped connection changes nothing; a queued message fails with the reason.

**API** (new `no_yolo_test.go`, modelled on `isolation_required_test.go`)
- One case each: create, chat, resume, extra project, held start, new VM (no clone job made), pause and answer, retry, backlog (still editable), several projects (no run saved, replay answered, unread refuses), run member and retry, approval mode, reattach, mode switch, project create and edit with conflict and audit.
- Codex `agent` mode still works in such a project. MCP and Gaffer starts still work.

**Gaffer**
- Plan, dry run, template, replay; outcome on and off; approval request and Decline; stage `yolo` and `''`; add pipelines.
- Next stage refused while the finished stage is kept; no VM made; a launch in flight taken up; restart, worker switch and send-back leave the session running; Ask me then Try again starts it; merge settings unchanged.

**Web**
- Unit cases in `launchBar`, `vmHost`, `agentLaunch`, `starts` and `reattachState`; one in `sessions.test.mjs` that continuations never carry `yolo`.
- Cases in existing browser suites: `add-project-edit`, `start-agent`, `session-board`, `gaffer-outcome`, `gaffer-factory`, `sessions`. No new suite. Check light, dark, 390 px and desktop.

#### 10. Docs

- `docs/projects.md`: a row in the field table and a section after "Only in a microVM", with these limits:
  - Not covered: `Let Codex decide`; "allow for this session"; bypass flags typed in a terminal; a separate copy of the repository on a machine; the same project saved on another machine; a link or other capitals; an agent started in a folder above the project.
  - A chat already on YOLO can take more messages until it stops.
  - Removing the project from reet removes the rule.
- `docs/factory.md` (YOLO), `docs/reet-microvms.md` (copies follow the project), `docs/structured-sessions.md` (reattach table, mode switch, restart recheck), `docs/mcp.md` (request approval), `docs/roadmap.md` (3B status).
- One changelog fragment, and one `docs/handoffs/log/<ID>.md` per pull request.

#### 11. Order of work

**Pull request 1, server**
1. Split `WorkPlace` out; isolation tests stay green.
2. Columns, patch rule, `NoYoloProjectFor`.
3. Broker gate, restart mark and recheck, error mapping.
4. New-VM planning, `askFirst`, several projects, `projectrun` codes.
5. Gaffer checks.
6. The `noYolo` API field last, then docs.

**Pull request 2, page.** Form, controls, codes, the two offers, browser cases, changelog fragment. Merge it only after the first, so the page never offers what the server does not enforce.

#### 12. For the owner to confirm

1. A chat already on YOLO can go on taking messages until it stops. I read "the running agent finishes" that way.
2. After a machine restart, a YOLO chat goes on by itself on Ask me with a notice, instead of being refused.
3. A microVM made by repository name is covered when a No YOLO project on that machine has the same repository.
4. Moving a YOLO session between chat and TUI is refused, unlike isolation, because it starts a new agent process.

**Left out:** a retry on Ask me inside a several-project run; the setting in MCP's project list; showing the inherited rule on a VM project's own form.

**Known gaps**
- A start checked just before the setting is saved can still go through, as with isolation.
- A VM clone stops matching if the original's GitHub repository is renamed or its project moves machine. Factory stages are still caught by the outcome's project.
- I did not test whether any agent acts by itself after a restore, before its next prompt. Check that with Claude Code before relying on the recheck.
- `gaffer_outcomes.go:487` checks the account setting only for mode `yolo`, not for "Follow the run". That gap was there before; the broker still refuses the launch.


### AMENDMENTS (these win over anything above; see Appendix B for the evidence)

A1. (1.2, 1.3, 2.5) A microVM made from a saved project records where it came from on its own `sync_agents` row: source project id and
    repository, written by `saveCloned` for a copy and for a clone (or wherever the VM's row is written, if that is earlier). Do not set
    CopiedFrom on clones. The rule reads that row first. By id when there is one: only that project's rule counts, so another saved project
    of the same repository does not. By repository only when no source id is recorded: VMs made by typing a repository's name, and VMs older
    than this. The migration fills the id from the VM's saved projects that have CopiedFrom. Removing or moving the VM's own project
    entry therefore changes nothing. The lookup stays live. Gap to document: a repository not learned yet.
    The same lookup is used before a VM is made, so a refusal comes first (planBrowserStart and Factory).
A2. (1.4) Also match a dir that is, or is inside, the worktree_path of a terminal session of this account and agent whose project_id is the
    rule's project. In runOutcomeSession the project check also runs after an unsent UnsureRequest is cleared.
A3. (1.5) For a VM's source, a No YOLO project saved inside the source's folder on the source's machine counts too.
A4. (1.1, 2.1, 2.3, 2.4) One broker helper settles a restart mark: `settleYoloRecheck`. No project rule for this account: clear and go on, reading
    nothing else. Rule allows: clear. Rule forbids: SetChatYolo(false), notice, go on. Unread, or the switch failed: one error meaning "not
    sent, YOLO could not be turned off", known to neverSent; ErrACPBusy stays as it is. A machine that cannot switch live is told to end the
    chat and continue it on Ask me. Called from promptChat, from a ChatControl steer, and from Ticket and Serve for a NativeView.
    It checks ONLY the project rule. The account's setting is not rechecked: that would change behaviour for people who never use this.
    Drop the account sentence, and leave docs/structured-sessions.md:718 alone (mention it to the owner instead).
A5. (2.3) Everywhere: ask first whether the account has any no_yolo project, and return at once if none.
A6. (2.2) In runOutcomeSession check where a session is really about to be asked for: after the merge gates, before the final takePlace, and
    once more before a VM is prepared. Never before awaitsDelivery, mergedPull, waits and acceptedStillStands. Reuse the existing
    refusal path for the state and MergeApproved.
A7. (2.6) SetStageMode keeps the result and the error of the read, and refuses for either only inside the callback when !before && after.

Defaults taken, to be told to the owner: a running YOLO chat goes on taking messages; after a machine restart it goes on by itself on
Ask me with a notice; moving a YOLO session between chat and terminal is refused.
Two pull requests: server first, then the page. The `noYolo` API field may land with the server; the page offers it only in the second.


---

# Appendix B. What two reviewers found wrong with the first draft

Evidence for the amendments. Turn each into a test where it can be one.

### 1.1 A YOLO OpenCode chat brought back by a machine restart can carry on by typing in its shared Terminal view, so it never reaches the plan's recheck.
EVIDENCE The plan rests on "every such prompt goes through promptChat". That is false for OpenCode's shared native view.

- The restart restores the chat with cs.yolo = rec.Yolo and starts it with NativeTerminal on for opencode (internal/terminalagent/chat_registry.go startQueued).
- The header's Terminal control then issues a ticket with NativeView. Broker.Ticket (internal/terminalbroker/broker.go:1856-1874) and Broker.Serve (bridge.go) check only the session state and capabilities, never YOLO.
- The view runs `opencode attach <address> --session <id>` against the same worker (internal/acpagent/native_view.go NativeTerminal), so a typed message starts a turn with no ACPPrompt from the controller.
- That turn's permission requests still come through ACP. chatSupervisor.publish answers them itself whenever cs.yolo is true (internal/terminalagent/chat.go:1319-1328), whoever started the turn.

Sequence: the setting is on, the machine's reet restarts, the person opens Terminal on the restored chat and types. The agent works on YOLO with yolo_recheck still 1.

The same turn also sets nativeBusy, which Controls() reports as Working. A queued "Send now" message then goes by ChatControl steer (chat_queue.go:351-352), not promptChat, wherever the agent supports steering.

Read in the code, not run.
FIX Settle the mark in one broker helper (still allowed: clear it; not allowed: SetChatYolo(false); unread or failed: refuse). Call it from promptChat, from Ticket and Serve when NativeView is set, and before a ChatControl "steer".

Safer still, also run it when a peer becomes ready after an instance change, so an idle restored chat is taken off YOLO before anyone can type. Keep the prompt-time check for when that attempt fails.

Add a test: restart, open the native view, expect the machine to be told Ask me first. Correct the sentence in section 1.

### 1.2 Removing or moving the microVM's own project entry in reet drops the rule while the VM and its copy of the code stay. YOLO can then start there.
EVIDENCE Step 4 of NoYoloProjectFor finds sources only through projects saved on the VM ("for each project saved on it"). With none left it returns nil.

- folderProjectDelete allows this for a GitHub clone in a VM. It answers "Project removed. Its reet microVM <name> stays on <host> with what is in it" (internal/api/folder_projects.go, the onVM message before DeleteFolderProjectFor). A copied project whose work has already landed gets there too, because copyFolderOf returns "".
- Moving the VM's project to another folder clears Origin and CopiedFrom in PatchFolderProjectFor (internal/store/store_folder_projects.go:730-733). The handler's copyAway check looks for copies of the edited project, not whether it is itself a copy.

Afterwards a start names the VM and a folder with no projectId. projectOnMachine is skipped, checkCreate finds no source and YOLO is allowed. Reconnect, chat/TUI switch and turning YOLO on in a chat use the same rule, so they are released too.

The plan's limit "Removing the project from reet removes the rule" is about the original project. Here the original is still saved with the setting on.
FIX Record the source on the VM, not only on its project. When saveCloned saves a project in a VM, store the source project's id (job.like.ID) and the repository on the VM's sync_agents row, and have step 4 read those as well as the saved projects. This still looks the rule up live, so turning it on or off keeps working.

VMs that already exist can be filled in from their current projects in the migration. Test: delete the VM's project, then move it, and expect a YOLO start by folder to be refused both times.

### 1.3 A microVM clone is matched to its original only by the original's current GitHub name. That name can be blank or change while the original stays saved on the same machine with the setting on.
EVIDENCE For a GitHub clone, saveCloned stores only Origin (CopiedFrom is set only when job.copy, folder_projects_github.go:518-523). The plan therefore needs the original's Repo() to be non-empty and equal. Repo() is Origin, else Remote (store_github_issues.go:35), and it can be lost in these ways:

- Moving the original to another folder on the same machine clears Origin and Remote (store_folder_projects.go:730-733). Remote is learned again only if the machine is online, can inspect and reports a GitHub origin. FolderProjectsToAskRemote also skips projects with is_repo=0.
- Remote is re-read periodically. Changing the checkout's origin to a fork, or removing it, overwrites Remote with the new value or "" (folder_projects_remote.go askFolderRemote, SetFolderProjectRemoteFor).
- A project just added by path has no Remote until it is first asked, so a VM made by repository name is not matched in that time.

In each case the clone in the VM takes YOLO again. Section 12 lists only a GitHub rename and a move to another machine.
FIX For a VM made from a saved project, match by the recorded source project id (job.like.ID, see the previous problem) and use the repository name only as an extra match for VMs made by repository name. Do not set CopiedFrom on clones, because the bring-back and clean-up code reads it as a folder copy.

For a VM made by name, treat a No YOLO repository project on the parent whose Remote was never learned (RemoteCheckedAt = 0) as unread, or list that gap in the docs.

### 1.4 After a No YOLO project is moved to another folder, worktrees made from the old folder no longer match it. A YOLO start in one that names no project is allowed.
EVIDENCE The plan says a move keeps the setting. In() matches a known worktree by the folder it was made from.

- WorktreeSourceDir and WorktreeSessionDirs return the folder in the original create (internal/store/store_projects.go:1378-1460), which is the old one. isolatedProjectAt uses the repository-name fallback only when neither is known (isolation_required.go:128-130), so the old folder is compared with the new p.Dir and fails.
- The project id does not help when the start carries none. projectId is optional on the create route.
- Factory's later stages send ProjectID "" and Dir = WorkDir (outcome_runs.go:2221-2223), then link the project after the start. The plan's own check on o.ProjectID covers the normal path. However, when UnsureRequest is set and launchSent is false, runOutcomeSession clears it and continues in the same pass (outcome_runs.go:2024-2036), after the new check was skipped. The plan relies on checkCreate there, and checkCreate sees only the worktree path.
FIX In NoYoloProjectFor, also match when any terminal_sessions row for this account and agent has project_id = the rule's id and a worktree_path that is dir or a parent of it. The project id is already on those rows.

In runOutcomeSession, run the project check again after an unsent UnsureRequest is cleared. Test: move the project, then start on YOLO in its old worktree with no projectId.

### 1.5 A microVM copy of a larger project does not inherit the setting from a No YOLO project saved inside that larger folder.
EVIDENCE Suppose /repo is saved without the setting and /repo/secret is saved with it. Copying /repo into a VM sets CopiedFrom to the /repo project. Step 4 then asks the rule for the source's host, id and folder, which is /repo. In() only matches a place equal to or inside the rule's folder (the `within` test in isolation_required.go:136-138), so /repo does not match /repo/secret and nothing is refused.

Step 4 also ignores dir on a VM. An agent started on YOLO directly in the copied secret folder is therefore allowed, although the same start on the machine is refused. The documented limit covers an agent started in a folder above the project, not one started in the project's own copy.
FIX In step 4, for a source found by CopiedFrom, also return a No YOLO project on the source's machine whose folder is inside the source's folder. The plan already treats the whole VM as one place, so refusing the whole VM is consistent. Add this case to the store tests.

### 2.1 The restart recheck in promptChat also enforces the account's Allow YOLO setting. That changes behaviour for people who never turn the project setting on, and it can leave a chat on an older machine unable to take any message. It is also outside the feature.
EVIDENCE Plan section 4: "Either forbids it: call SetChatYolo(false)" and "the switch fails: return the error and send nothing". Today promptChat (internal/terminalbroker/chat.go:1331 on) never reads the account's YOLO setting, so a running YOLO chat keeps taking messages after an owner turns it off. The plan marks every yolo=1 row whenever the connector's instance id changes, which every connector upgrade does, whether or not any project has the setting. SetChatYolo returns ErrACPApprovalUnsupported when the machine's chat descriptor has no Approval (acp-approval-v1). A YOLO create needs only caps.Yolo (checkCreate), so such chats can exist: every later message would fail, and turning YOLO off by hand fails for the same reason. yoloAllowed() (broker.go:1116) also returns false when the settings read fails, so one failed read would switch an allowed chat to Ask me instead of being treated as unread.
FIX Recheck only the project rule in promptChat. Drop the account branch and its notice sentence, and treat the docs/structured-sessions.md:718 mismatch as separate work. When no project rule applies, clear the mark and send as today. Where a rule does apply and the machine lacks live approval switching, refuse with a sentence that says to end the chat and continue it on Ask me, not the bare "cannot switch" error.

### 2.2 The Factory check placed straight after waitsForAnother refuses merge stages that would start no agent. Finished or waiting work is marked as failed, and the merge approval is taken back.
EVIDENCE In runOutcomeSession (internal/gaffer/outcome_runs.go) the merge stage has several exits after that point that start no session: awaitsDelivery sets delivery_review; mergedPull records "Already merged on GitHub" and moves on as done; `waits` sets ready_to_merge; acceptedStillStands sends the delivery back or waits for checks. With the plan's early check, a run on YOLO whose pull request is already merged would end as `unfollowed` with "The Merge stage was not started", and one that should stop at Ready to merge would never reach it. This breaks the agreed default that the setting does not affect merging by itself, and it hits work in hand when the setting is turned on.
FIX Do not check at the top. Check where a session is really about to be asked for: after the merge gates, beside the second chatPrincipal check and before the final takePlace, using o.AgentID, o.ProjectID and o.Dir. Add one more check inside the `o.EachInVM` block, before needsVM/takePlace/prepareVM, so that no VM is made. The existing error path after the launch already sets failed or unfollowed and clears MergeApproved, so reuse its wording and state.

### 2.3 sessionYoloRefusal refuses as "unread" whenever the session's recorded create cannot be read, even for an account with no No YOLO project. Reconnecting, switching mode or turning YOLO on could then be refused for someone who never used the setting.
EVIDENCE Plan section 4: "plus the extra folders from TerminalCreateFor. If that create cannot be read, it refuses as unread." TerminalCreateFor (internal/store/store_maintenance.go:99-110) returns only (Create, bool): false covers a missing row, invalid JSON and a database error alike. Its callers today treat false as nothing to do: unplaced (session_mode.go:315) and releaseExtraWorktrees (session_isolation.go:291). A missing record should be rare, since a create is reserved with its session, but the refusal would be new and its sentence would blame a project setting that nobody turned on.
FIX Ask first whether the account has any no_yolo=1 project, and return nil at once if it has none. Read the create for its extra folders only after that. Refuse as unread only when a rule exists and the folders cannot be read.

### 2.4 When the automatic switch to Ask me fails before a queued message is sent, the queue says that delivery is uncertain, although nothing was sent.
EVIDENCE The plan adds only the new project error to neverSent. The recheck can also return SetChatYolo's own errors: ErrACPApprovalUnsupported, ErrOffline or a lost reply. stepChatQueue (internal/terminalbroker/chat_queue.go) recognises only a short list as failed, and neverSent covers ErrACPLongPromptUnsupported, ErrChatOff, ErrInvalid and ErrNotSent. Everything else ends as "uncertain": "Delivery was not confirmed. Check the conversation before retrying." The comment on neverSent keeps "uncertain" for a message the machine may have taken.
FIX Wrap any failure of the recheck's switch in one broker error meaning "not sent, YOLO could not be turned off", and add that error to neverSent. Keep ErrACPBusy as it is, so the message stays queued. Test a queued message with an unsupported machine and with a lost switch reply.

### 2.5 Matching GitHub clones in a microVM by repository also catches a clone made from a different saved project that never turned the setting on. The checks made before the VM look only at that project, so the VM is made first and the start is refused afterwards.
EVIDENCE Projects are unique by (user, host, dir) (folder_projects_agent_dir), so one machine can hold projects A and B of the same repository. Section 3 step 4 matches any parent project with the same Repo(). saveCloned (internal/api/folder_projects_github.go:508 on) stores only Origin for a GitHub clone and sets CopiedFrom only for a folder copy, so the VM does not say it came from B. If only A has No YOLO, planBrowserStart checks job.like = B and passes, and the Factory check on o.ProjectID = B passes. The broker then finds A's rule for the VM. A browser start pauses to ask, but a Factory pipeline with a VM of its own makes the VM and then fails. Work in B's own folder on the machine is still allowed on YOLO, so the two places disagree. Section 12 item 3 asks the owner only about VMs made by typing a repository name.
FIX Use the same source lookup before a VM is made: check the parent machine and repository as well as the project id, both in planBrowserStart and before prepareVM, so the refusal comes first and names project A. Add this case (two projects of one repository, one with the setting) to the question for the owner and to the tests.

### 2.6 Reading the rule for every stage mode other than `ask` can refuse a change that turns YOLO off, when the rule cannot be read.
EVIDENCE The plan for SetStageMode reads the rule before the write "only when the mode is not ask" and gives an "Unread, any other" refusal. Mode "" on a run that is on Ask me takes a stage from YOLO to asking: stageYolo is `st.Mode == "yolo" || st.Mode == "" && o.Yolo` (internal/gaffer/outcome_decide.go:645). The plan's own Continue on Ask me button sends "" in exactly that case. The agreed default is that turning YOLO off is never refused.
FIX Keep the read before the callback, but hold its result and its error. Refuse for either one only inside the callback when `!before && after`. Add a test that mode "" on an Ask me run succeeds while the rule cannot be read.

