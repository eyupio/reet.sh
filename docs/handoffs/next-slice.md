# Handoff: choose and plan the next slice

Written 29 December 2026, and brought up to date the same day after work orders from every page
([ORDER-EVERYWHERE-2](log/ORDER-EVERYWHERE-2.md)).

**The planned slices are done.** What is left in section 3 is not suggested now, and why is said there. Ask the owner what they
want next, or look for new work in docs/roadmap.md. Do not build until they say so. Check line numbers and claims again
before relying on them.

This file grants nothing. What may be built or merged is for the owner to say in the session that does the work.

## 1. Where things stand

Merged in the last session, newest first:

| Pull request | What |
| --- | --- |
| #1471 | Start an agent keeps its form while its words are in Factory, and offers the same ways on everywhere |
| #1470 | more merges made on GitHub are noticed, and a sent-back agent is told what holds the merge |
| #1469 | the card names the first backup a machine can run, and says why a stage kept its tier |
| #1468 | a chat says Ask me as soon as its machine brings it back asking |
| #1466 | a work order pasted in Start an agent goes to Factory's review from every page (ORDER-EVERYWHERE-2) |
| #1465 | six small faults: send-back words, several projects, old issues, two YOLO rules, one MCP answer (SMALL-FIXES-4) |
| #1464 | no route puts a stage on an agent the machine says it cannot run (BACKUP-MACHINE-3B) |
| #1463 | held merges do not stop new outcomes, and a merge made by hand on GitHub is noticed (HELD-MERGES-4D) |
| #1462 | Factory asks Allow YOLO before it starts a stage, and offers Continue on Ask me (YOLO-SETTING-3B) |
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

- main was green at `ea8e71d5` (#1471) on 30 December 2026, image and binary release included, and dev.reet.sh ran it. See
  what it runs now with `curl https://dev.reet.sh/api/version`.
- The unstable tests were gone through on 30 December 2026: [log/UNSTABLE-TESTS-1.md](log/UNSTABLE-TESTS-1.md). What is
  left is in [flaky-tests.md](flaky-tests.md).
- #1393 ("Leave microVM projects out of start choices") is open, conflicts with main, and is not ours. Look at it
  before changing the start dialog.

## 2. What to do

1. Read this file, AGENTS.md, CONTRIBUTING.md, docs/roadmap.md, docs/handoffs/stage-4.md and stage-5.md.
2. See that main is green at its head, image and binary release included. If it is not, find the cause first.
3. Have the owner choose the slice, then plan it with a workflow: read the code, draft, then have others try to refute
   the draft. Prototype the server part outside the branch if a claim needs proof.
4. Ask only the decisions that are the owner's, one at a time, the recommendation first. Then ask whether to build it. Do not
   build until they say so.

To start the new session, the owner can say: "Read docs/handoffs/next-slice.md and help me choose the next slice."

## 3. Candidates

None needs a machine update or a migration unless it says so. All can be built and tested on fixtures.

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
- When Gaffer decides after a usage limit and no backup can run on the machine, reet stops and leaves it to the person. The
  session stays open (29 December 2026).
- The issue of an outcome dropped to keep thirty is hidden, with **Bring back** (29 December 2026).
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
