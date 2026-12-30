# Stage 5: continuous work in small releases

The live continuation note for [stage 5 of the roadmap](../roadmap.md#5-add-continuous-work-in-small-releases). Same process as
stage 4: one slice per pull request, a regression test that fails without the change, a handoff entry in `log/`, a changelog
fragment where a person would notice, merge when green and reviewed.

## The person's decisions (21 December 2026)

- **Order:** the local queue (5A) is built now, on fixtures and off by default. Then the person runs
  [checkpoint C](checkpoint-c.md), stage 4's supervised trial. GitHub intake (5B) starts only after it.
- **A place on the machine:** a pipeline holds its place only while a stage is starting or working. When it waits for the
  person, the next one starts; its own next stage waits for a place again.
- **When the pipeline before it stops short** (22 December 2026): the one that starts after it keeps waiting, says it is
  blocked, and starts by itself if the first is tried again and finishes. The person can start it anyway or stop it.

For GitHub intake (27 December 2026):

- **A new issue** with the label is shown on the Factory page. Nothing runs, and no model is asked, until the person
  starts it.
- **The link back:** the pull request says "Closes #N". reet writes nothing on the issue itself.
- **Edited, closed or its label removed after the start:** the work carries on from the text the person approved, and the
  pipeline says what changed. The person decides. An issue not started yet updates, or leaves the list.

## Progress

| Slice | Handoff entry | State |
| --- | --- | --- |
| 5A-1 A limit on the pipelines that work at once on a machine | QUEUE-LIMIT-5A | Merged in #1305 |
| 5A-2 A pipeline starts after another is done | START-AFTER-5A | Merged in #1309 |
| 5A-3 Start next: the person moves a waiting pipeline to the front | START-NEXT-5A | Merged in #1311 |
| 5A-4 A machine that is away keeps its queue waiting, and the person can pause the queue | PAUSE-AWAY-5A | Merged in #1314 |
| 5A-5 The queue's fixture: a backlog drains once through a restart, a failure and a cancellation | QUEUE-GATE-5A | Merged in #1315 |
| Checkpoint C supervised trial | CHECKPOINT-C-RESULTS | Run on 22 and 27 December 2026: [results](checkpoint-c.md#results) |
| 5B-1 A machine reads a repository's labelled issues | ISSUES-READ-5B | Merged in #1405 |
| 5B-2 A project opts in with a label, its issues wait on the Factory page, and the person starts one | ISSUES-LIST-5B | Merged in #1406 |
| 5B-3 The pull request closes its issue, and the pipeline says when the issue changed | ISSUES-LINK-5B | Merged in #1407 |
| 5B-4 The intake's fixture: one issue becomes one outcome, once | ISSUES-GATE-5B | Merged in #1409 |
| 5C-1 Queued work waits for a plan that is used up | PLAN-USED-UP-5C | Merged in #1435 |
| 5C-2 Work orders, templates and agents can start a pipeline after another | START-AFTER-5C | Merged in #1438 |
| One real issue, run by the person to a merged pull request | ISSUES-REAL-5B | Run on 28 December 2026 |

Update this table in the pull request that lands a slice.

## 5A · Queue locally

What the roadmap asks for and where it is met: **waiting** and **running** and **capacity** are 5A-1, cancellation is the
outcome's own Stop (tested in 5A-1), **blocked** and **dependencies** are 5A-2, **priorities** are 5A-3. The queue is the
Factory's own pipelines, in the record they already have. There is no second store of work to keep in step.

1. **5A-1 Limit.** `GafferCrew.PipelinesAtOnce`, set in Your Factory crew, 0 (no limit) until the person sets one. See its
   entry for what counts as holding a place.
2. **5A-2 After another.** `GafferOutcomeSession.After`: a pipeline of the same outcome that must be done first. Only one
   planned before it, so no two can wait for each other.
3. **5A-3 Start next.** One action on a waiting pipeline. Work that has begun still goes first.
4. **5A-4 Away and paused.** The person chose on 22 December 2026: queued work waits for a machine that is away and starts
   by itself when it is back; a pause lets the stage at work finish and starts no new session, not even the next stage.
5. **5A-5 Fixture.** The stage's ship gate for the queue, as SHIP-GATE-4A was for delivery.

## 5B · GitHub issues from one repository

reet's server has no GitHub sign-in. The project's machine reads the issues with its own `gh`, as it lists repositories
today, so there is no webhook, no new token and no public address. Issues show within a few minutes, and none arrive while
the machine is away.

1. **5B-1 Read.** A new machine command, behind a negotiated feature name: the open issues of one repository with one
   label, by title, and one issue whole. Pull requests are left out. Nothing asks for it yet, so machines can be updated
   first.
2. **5B-2 Wait and start.** The project's settings gain **GitHub issues**: off by default, a label, one project for the
   whole account at first. An older machine says that it has to be updated. The server reads every two minutes and
   keeps one record for each repository and issue number, so a repeated read never makes a second one. An issue shows its title and author. **Start** reads it whole and opens the
   usual outcome form filled in with it, where the plan, crew and approvals are chosen as today. **Not this one** hides it.
   Clearing the label stops the reading only: records and work already begun stay.
3. **5B-3 Link.** The outcome remembers its issue. With one pipeline its pull request says "Closes #N"; with several, each
   says "For #N", so the first merge does not close an issue that is half done. The pipeline shows the issue, and says when
   it was edited, closed or lost its label after the start.
4. **5B-4 Fixture.** The ship gate on fixtures: a repeated read, an edit, a removed label, a pause, a restart and a machine
   going away, and still one outcome for one issue. Then the person runs one real issue through to a reviewed pull request.

Settled without asking: the issue's text is given to agents as the task's description, marked as written by its author, and
never as an instruction to reet. Only people with triage access can label an issue on GitHub, and the person reads each one
before it starts, so there is no list of allowed authors.

## Boundaries

- Fixtures only. No real provider calls. Prompts are never sent automatically outside work the person approved.
- Current limits stay: Gaffer follows at most ten sessions at once, and an account starts at most three outcomes at once.
- No microVM changes beyond what a slice names in its entry.
