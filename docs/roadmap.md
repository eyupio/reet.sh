# reet.sh roadmap and implementation handoff

**Start with 1A.** This is the delivery order for the next releases. Each numbered stage delivers something useful on its own. The first two changes can ship independently of any new API, migration or navigation redesign. Estimates are planning targets for one contributor, subject to review and testing.

> **Give your coding agents work on your machines. See what needs you. Review what they deliver.**

Design first for one developer with one machine and one agent. The same experience should scale to a fleet. A session lets you work directly with an agent. Factory coordinates several steps towards a reviewed change. Both belong behind one clear invitation to start work. Keep self-hosting, existing agent accounts, optional hosting and no telemetry.

| Order | User value | First useful release |
| --- | --- | --- |
| 1A · Identity | I understand reet before choosing how to host it | Copy and examples, target half a day |
| 1B · Home | I know where to start and where to return | Existing actions regrouped, target one to two days |
| 2 · First task | I can finish useful work and find the result | Guided first task and return journey |
| 3 · Consistent execution | The same request has a predictable result from any supported interface | Shared preview and launch rules, one path at a time |
| 4 · Dependable delivery | I can leave work running and trust the review | Recovery and evidence against the delivered revision |
| 5 · Continuous Factory | Approved work keeps moving while I am away | A durable local queue, then one issue source |
| 6 · Economics | I can judge whether automation saves time and money | Local measurements and optional budget limits |

## 1A · Restore the identity in the first release

- [x] Put the promise above first in `docs/index.md`, the README opening and `PRODUCT.md`. Follow it with one example, “Fix the failing retry test, run the suite and show me the changes.” Move the self-hosted and hosted choices immediately below the explanation. Keep install commands, existing URLs and the sign-in path.
- [x] Use one vocabulary in the quick start and empty state. **Work with an agent** opens a conversation. **Deliver a change** asks Factory for a plan. **Waiting for you** means a decision is needed. Introduce Gaffer as the assistant when it first helps. Explain crews, tiers, pathways and work orders only where someone edits them.
- [x] Lead with the path from one connected machine to a result. Link to advanced fleet setup, reusable skills and isolation afterwards. Check page titles, descriptions, links and the rendered first screen on a phone and desktop.

**Ship when** a first-time reader can describe what reet does, identify where work runs and find the first action without reading about deployment options. Ask three unfamiliar users to do this and record the words that confused them. Ship the copy independently and use feedback for 1B.

**Status** — implemented in #1233 (ROADMAP-IDENTITY-1). The three-reader check has not been run.

## 1B · Give Home one obvious starting point

- [x] In `web/src/lib/home/StartWorkbench.svelte` and `Home.svelte`, make **Start work** the single primary starting area. Keep **Work with an agent** one click away and follow with **Deliver a change** and a sentence explaining the extra review. Reuse the existing launchers. Keep terminal, save for later and direct shortcuts available. Avoid adding a new wizard.
- [x] Keep **Waiting for you** first when action is needed. Show one next action per item. Otherwise prioritise resuming active work, then starting something new. Preserve Desks, deep links, keyboard access and read-only accounts.
- [x] When a prerequisite is missing, offer the specific next step. A user with a working agent can start directly even if Factory has no project or Gaffer provider. Preserve terminal-only agents.

**Ship when** new, returning, blocked and read-only accounts reach the correct existing action. Extend `web/tests/workbench.e2e.mjs` and `web/tests/first-session.e2e.mjs`. Check keyboard focus, both themes, 390 px and desktop. No launch payload, authority or stored preference changes in stage 1.

**Status** — implemented in #1234 (START-WORK-1B), with the browser suites above. No real-user check has been run.

## 2 · Complete the first useful task

- [x] Build on `home/FirstRun.svelte` and `home/firstRun.ts`. Keep the safe folder check. Offer an optional useful follow-up such as “Explain how to run this project's tests. Do not change files.” Let the person supply their own task or skip the guide. Never run a paid prompt automatically.
- [x] Carry project and task through direct work, planning, saving for later and pasted work orders. Detect a contract and open the existing review with the original text preserved. Show the destination and approval mode before launch. Keep advanced settings folded.
- [x] Give the finished item a summary, evidence or transcript and a route back after refresh. Explain the distinction between an agent stopping and a verified delivery. Keep acceptance and merge separate.
- [ ] Test whether people can locate ongoing work before reorganising navigation. If they struggle, group backlog, sessions and outcomes under Work, machines and skills under Resources. Preserve routes and direct tools. Present templates and pathways in one chooser with their different effects explained.

**Status** — the first three items are implemented (FIRST-TASK-2A, CARRY-TASK-2B, RETURN-2C). The fixture review of the whole journey is SIMPLICITY-2D; the fourth item waits for observation of real people, as does checkpoint A. A pasted work order is recognised in Factory and in Home's Start an agent, launch bar and backlog (ORDER-ANYWHERE-2B); Start an agent opened from Sessions, Machines or a desk does not offer it.

**Foundation checkpoint A** — observe five new users on a ready machine. Target four completing a useful task unaided and finding it again after reload. Target under two minutes to submit the task from Home. Record setup time separately, plus wrong turns and abandoned attempts. Use voluntary observation or local test records. Fix the largest obstacle before widening the interface.

## 3 · Make every supported start predictable

**Rule** — equal intent, permissions, project policy and machine capabilities should produce the same effective plan. A restriction must be visible before the user commits. Keep existing public request formats and permission boundaries.

### 3A · Characterise current behaviour and fix misleading instructions

- [x] Start with fixture tests for one direct session, one two-stage delivery with criteria and one continuation. Replay through applicable routes below. Capture the resolved request and actual worker launch. Compare behaviour, excluding generated IDs and timestamps.
- [x] Add the required stable `request_id` to the start example in `internal/api/builtin_skills/factory-contract/mcp.md`. Test the example against the tool schema. Reuse the ID on retry. Distinguish a valid document from an executable request, including paste-only Tell and Send back instructions.
- [x] Show requested versus effective agent, model, effort, backups, skills, environment and limits. Flag ignored crew suggestions and substitutions before start. Offer a supported alternative or block an unmet hard requirement.

**Status** — the fixture tests are in START-MATRIX-3A, and its findings are in `docs/handoffs/start-matrix.md`. Each finding names the slice meant to resolve it. The MCP start example and the check's answer for paste-only sections are MCP-START-DOC-3A. Requested and effective settings before start are EFFECTIVE-PLAN-3A, in New Factory outcome's Confirm launch and both checks.

| Surface | Implementation starting point | Regression to prevent |
| --- | --- | --- |
| Direct, machine, project, Desk, backlog and HTTP session | `internal/api/terminal.go`, `session_isolation.go` in the same directory | Lost project, model, effort, provider, branch or isolation |
| Gaffer session | `internal/api/gaffer_start_session.go` | Different defaults or bypassed folder trust. Keep the internal start tool private |
| Factory, template, pathway and pasted order | `web/src/lib/GafferOutcome.svelte`, `gafferOutcome.ts` | Lost overrides, backups, criteria or skills |
| HTTP check and create | `internal/api/gaffer_outcomes.go`, `gaffer_workorder.go` | Preview and start resolving differently |
| MCP check, start and continuation | `internal/api/gaffer_factory_mcp.go`, `gaffer_workorder_mcp_test.go` | Ignored crew, fixed 12-review/24-hour limits, omitted VM requirement or steering reported as applied |

### 3B · Share resolution incrementally

- [ ] Extract common resolution from existing handlers in Go. Start with project and worker defaults, then environment, limits and approval rules. Keep session and delivery execution distinct. Return applied values, warnings, required human actions and blocking reasons. Reuse the result for preview and revalidate permissions, capabilities and revision on start.
- [ ] Apply mandatory project isolation and approval rules on every route. A required microVM that cannot start must never fall back to the host. Restrict caller overrides to permitted values. Keep trust, unattended execution, controller access and merge authority separately granted. Do not expose a new external session tool merely to achieve symmetry.
- [ ] Migrate one route per change. Compare old and new resolutions in tests before removing duplicate logic. Preserve older clients and negotiated machine capabilities. Define explicit behaviour for unsupported options and ask for confirmation on material changes.

**Status** — one session's start resolves in `resolveSessionStart` (RESOLVE-GAFFER-3B): the machine, the project, the person's defaults, then the worktree, with what it filled in and what blocks it. Gaffer's own session tool and Start an agent use it (RESOLVE-DIRECT-3B). New Factory outcome's check and create now refuse an agent the machine says it cannot run, with the rule the MCP start uses (FACTORY-AGENT-3B). MCP starts take the limits the person last started an outcome with in New Factory outcome, kept on the server, else 12 reviews and 24 hours (MCP-LIMITS-3B). Factory's own stage launches use the shared resolution too, and a pipeline that works in a microVM has an explicit guard: without a ready VM it is not started, never started on the host (FACTORY-LAUNCH-3B). Pipelines added to a microVM outcome are checked for VM room before saving (CONTINUE-VM-3B). A stage started without reet's skill tools, on a machine that cannot take them, is defined behaviour (checkpoint B). A project can keep agents to a worktree or a microVM, refused by the server on every route that would use its own folder (ISOLATION-WORKTREE-3B), or to a microVM alone, with no fallback to the machine (ISOLATION-VM-3B). A project can also keep reet's YOLO out, refused by the server on every start, reconnect and Factory stage (NO-YOLO-1), and set in its form (NO-YOLO-2). A chat that a machine restart brings back on YOLO asks the Allow YOLO setting again too (YOLO-RESTART-3B). A start, added pipelines and a template launch are refused when the saved crew or a pathway puts a stage on an agent the project's machine says it cannot run, instead of failing when that stage launches (CREW-CHECK-3B). Factory asks the Allow YOLO setting where it asks the project's, before a microVM is made or a session is ended, and offers Continue on Ask me (YOLO-SETTING-3B).

**Foundation checkpoint B** — run the matrix with an unavailable worker, denied crew choice, missing VM, untrusted folder, changed project, expired permission and lost response. Require zero unexplained differences, zero duplicate launches on retry and zero silent weakening of isolation or approval. Re-run stage 2. Only then expand unattended execution.

**Status** — run on fixtures in CHECKPOINT-B-3, reported in `docs/handoffs/checkpoint-b.md`: the three targets were met on every route, and the stage 2 browser suites were re-run. Unattended execution was not expanded. Real people and real agents were not part of it.

## 4 · Make delivery dependable

- [ ] Reuse Factory history, session recovery, Babysit and delivery review. Give waiting, unavailable, retryable, failed and uncertain work a clear next action in Home. Distinguish stopping supervision from stopping a worker. Reconcile the recorded attempt with the machine before retrying. Never replay an uncertain side effect automatically.
- [ ] Start with one project policy for required tests, review independence, outstanding comments and evidence tied to the current commit. Enforce required gates at acceptance and again before merge. Explain missing checks, stale evidence and permitted overrides. Preserve human approval by default.
- [ ] Route failed checks and review feedback back to the responsible worker within bounded retries. Escalate repeated failures to one attention item with the reason, attempted fixes and choices. Retain evidence after a session ends.

**Ship when** a fixture survives a controller restart, worker disconnect, failed check, changed PR head and lost approval response. It produces one delivery, refuses outdated evidence and never merges twice. Run a supervised trial on a disposable repository before enabling unattended work.

**Status** — planned as 4A (never deliver twice or on stale evidence), 4B (a next action for every stuck item in Home), 4C (one project delivery policy) and 4D (feedback back to the worker, within a limit), with the plan and progress in `docs/handoffs/stage-4.md`. A merge stage tried again after its session ended no longer starts a second merge when GitHub already has it at that commit (MERGED-ONCE-4A). Just before an accepted delivery merges, GitHub is asked about its pull request: one at another commit, with a failing check, an open review thread or changes requested goes back to review with the reason (MERGE-GATE-4A). A browser merge approval whose answer was lost is recorded once when sent again (MERGE-APPROVAL-ONCE-4A). The ship gate's fixture passes: one delivery through a controller restart, a failed check, a changed pull request head, a lost approval response and a worker that disconnects mid-merge refuses outdated evidence and merges once (SHIP-GATE-4A). A Factory launch whose machine did not answer waits in Home as "Not sure it started" with "Check the machine", which takes up a session that did start, instead of showing as failed with Try again (UNCERTAIN-LAUNCH-4B); an MCP client checks it the same way, and its retry waits for that check (CHECK-MACHINE-MCP-4B). A pipeline nothing follows while its worker still runs waits as "Not followed" with "Follow again" and "Stop the worker", instead of being filed under finished (NOT-FOLLOWED-4B); an MCP client the person allows stops that worker the same way (STOP-WORKER-MCP-4B). A pipeline that failed on a machine that is not connected says "Waiting for <machine>" with no Try again until it is back (WAITING-FOR-MACHINE-4B). A pipeline whose later stage could not start waits as "Failed" with the reason, as one whose first stage could not, instead of being filed under finished; what the person stopped stays there (LATER-STAGE-REFUSED-4B). Gaffer accepts a delivery only after a verify stage that ran on another agent or model than the work, and the verify stage now takes the crew's heavy worker (INDEPENDENT-VERIFY-4C). The gate just before a merge names every failing check, open thread and change request, and a check still running makes the merge wait for it instead of sending the delivery back (MERGE-GATE-NAMES-4C). Accepting a delivery, by a person or an MCP connection, is refused on the same policy, each piece named; a check still running does not refuse it (ACCEPT-GATE-4C). Each project stores its own delivery policy (required checks, and whether open threads, change requests or a same-agent verify are allowed), edited on the project and read by every gate, Gaffer's included (DELIVERY-POLICY-4C). The person can accept over a project's delivery policy with a recorded reason where the project allows it (OVERRIDE-4C). Sending a pipeline back is limited to three times without the person (SEND-BACK-LIMIT-4D), and a merge gate that finds a failing check or an open thread sends the work back to the worker within that limit (GATE-SENDS-BACK-4D). So does a pull request that conflicts with its base branch (GATE-CONFLICT-4D). After the verify stage Gaffer, where it decides, sends a delivery back for the same things, conflicts aside, and waits up to an hour for checks still running (DELIVERY-CHECKS-4). An acceptance and its evidence now outlive the pipeline's history trim (ACCEPTANCE-KEPT-4D), the last planned slice of stage 4. New Factory outcome now sends, shows and counts the verify stage a pipeline's criteria add, on the Heavy worker the dialog shows, a work order's suggestion included (VERIFY-CREW-4C, STAGE-COUNT-VERIFY-4C). A pipeline without acceptance criteria now waits for the project's required checks before its merge stage starts, and a failing one takes the merge approval back and names the check (MERGE-CHECKS-NO-CRITERIA-4C). A machine now reports the project's named checks before its cap of 40, so a required check on a pull request with more checks is no longer read as not reported; an older machine keeps the wait, with a note that the check may be past its cap (CHECK-CAP-4C). A pull request GitHub gives no head commit for makes the merge wait, instead of merging on checks nobody read (CHECK-HEAD-4C). The supervised trial on a disposable repository was run on 22 and 27 December 2026, with the person making every reet decision. It found one merge of a commit nobody had reviewed, fixed in #1324, and met its targets after that; a change request from a second GitHub account was not tried, and of the 32 smaller findings in `docs/handoffs/checkpoint-c.md` every one is fixed but one, a failed Gaffer decision whose likely causes are removed and not confirmed (CHECKPOINT-C-RESULTS).

### Carry forward real-world checks alongside stages 2–4

Use the [device ledger](device-checks.md) and [real-agent procedures](handoffs/real-agent-checks.md) as evidence records. Record build, adapter version, device, result and remaining limitation. An unrun check stays open. Use fixtures until authorised for real accounts, machines or provider calls.

- [ ] **Before widening defaults** — complete signed-in Claude Code and Codex checks, typed questions on a phone and screen reader, and authenticated GitHub CLI access to Git. Respect deferred login checks. Keep existing opt-ins until the corresponding gate passes.
- [ ] **Before relying on attention states** — check Claude Code, Codex and OpenCode terminal questions. Reproduce missing waiting states for Cline, Antigravity and Copilot. Verify complete plan text, queued questions, answer targeting, slash commands and background work. Add missing UI only for confirmed gaps. The Antigravity ledger reader exists separately. Wire it into chat only if real turns still disappear and tests prove correct attribution.
- [ ] **Before claiming mobile reliability** — test drafts, queued sends, short reconnects, notification deep links, push repair and optional sound on a real phone. Confirm the phone dialog suite on the target runner.
- [ ] **Before expanding fleet automation** — verify single-use enrolment, token boundaries, local lock, proxy sign-in behaviour and relay visibility. Check pilot update, rollback and setup copy on disposable machines. Keep these as maintenance checks outside the first-run journey.

## 5 · Add continuous work in small releases

1. **Queue locally.** Persist ready, waiting, running and blocked work with dependencies, priorities, capacity and cancellation. Start with one machine and one free slot. Preserve current safety limits. A second task waits, survives restart and runs once when capacity returns.
2. **Connect one source.** Opt a single repository into a GitHub issue label. Map source and issue to one work item. Reconcile duplicate events, removals and changes. Treat issue content as task input only. Pause intake without losing active work. Demonstrate one issue becoming one reviewed PR with a link back.
3. **Expand on evidence.** Add multi-machine placement, rate-limit-aware scheduling and draining after the single-machine trial. Consider scheduled work and other trackers only after measuring demand. Keep automation opt-in and provide a visible pause control.
   Done ahead of the trial, as you chose on 28 December 2026: work waits for a plan that is used up
   (see [the handoff](handoffs/log/PLAN-USED-UP-5C.md)). The rest is open.

**Status** — planned in `docs/handoffs/stage-5.md`, in an order the person chose on 21 December 2026: the local queue, then checkpoint C's supervised trial, then GitHub intake. The person can limit how many pipelines work at once on a machine; the others wait for their turn, survive a restart and start once (QUEUE-LIMIT-5A). It is off until they set it. A pipeline can also start only after an earlier one of its outcome is done, and is blocked, for the person to settle, if that one stops short (START-AFTER-5A). The person can have a waiting pipeline start next, or stop it alone (START-NEXT-5A). The person can pause the queue, and queued work waits for a machine that is away (PAUSE-AWAY-5A). A project can name a GitHub label: its open issues with that label wait on the Factory page, and the person starts the ones they want (ISSUES-READ-5B, ISSUES-LIST-5B). The pull request names its issue, and the page says when a started issue changes (ISSUES-LINK-5B). One fixture backlog drains through a restart, a failure, a cancellation, a pause and a machine going away, and starts each task once (QUEUE-GATE-5A). One fixture issue, read again and again, edited, unlabelled, paused, restarted and cut off from its machine, is still one outcome (ISSUES-GATE-5B). Checkpoint C has been run (CHECKPOINT-C-RESULTS). One real issue has been taken from its label to a merged pull request that closed it (ISSUES-REAL-5B). A supervised backlog has not been drained yet; its steps are in `docs/handoffs/backlog-trial.md`.

**Ship when** a supervised backlog drains without duplicate work, required approvals remain intact and failed jobs can be recovered individually. Disable intake to roll back while preserving records.

## 6 · Show the return on automation

- [ ] Derive time to acceptance, first-pass acceptance, rework, waiting time and human interventions from local events. Define the denominator and report missing observations. Record a baseline before changing defaults.
- [ ] Show token coverage and distinguish metered use from subscriptions. Offer spend limits only where pricing and usage support them. Explain uncertainty and stop or request a decision at the configured limit.
- [ ] Compare workflows on similar tasks only after sufficient observations. Show sample size and let the user approve changes. Defer automatic optimisation.

**Ship when** an owner can trace a sample delivery's time, retries and known cost back to its events. Missing data must never appear as zero cost.

**Status** — planned in `docs/handoffs/stage-6.md`, with what the person decided on 28 December 2026: these figures come before stage 5's supervised backlog, they go on the Usage page, and there are no spending limits yet. A finished pipeline shows its time to finish, its waits for the person, what was sent back and the cost its agents reported (DELIVERY-FIGURES-6). The Usage page's **Factory** section gives those figures over every pipeline that finished in the chosen period (USAGE-FACTORY-6). One fixture delivery with a failed launch, a send-back, three waits and an agent that reports no cost has each figure traced to its events (FIGURES-GATE-6). The baseline waits for the supervised backlog, whose steps are in `docs/handoffs/backlog-trial.md`.

## Scope and handoff discipline

The active backlog is above. Use [Factory behaviour](factory.md), the [handoff index](https://github.com/eyupio/reet.sh/blob/main/handoff.md) and its log for evidence. The old Gaffer pause sequence and historical delivery plans do not set the implementation order. Keep their approval boundaries and outstanding real-world checks.

Existing structured chats, model controls, session recovery, worktrees, optional microVMs, review cards, skill sync, Desks, mobile persistence, access controls and CI sharding are baseline capabilities. Extend them only for a demonstrated gap. Leave public-list URL migration, additional marketing pages, animation variants and unrelated administration out of this sequence. Revisit them when they address an observed problem.

For each change, identify the stage and failing scenario, add the smallest regression test, run the affected suites from `CONTRIBUTING.md` and record what remains unverified under `docs/handoffs/log/`. Follow `AGENTS.md` for user-visible fragments. Link evidence before retiring a task. Keep this page as the single implementation order and review it at each checkpoint.
