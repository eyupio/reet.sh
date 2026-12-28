# Machine maintenance

Housekeeping for your machines, in **Account → Maintenance**. It has two tasks, each with its own schedule and last-run line: the reet microVMs that were left behind, and the worktrees of finished sessions. A worktree is removed only when its work is saved, and its branch is kept until its work is [in main](branch-pruning.md#automation). A microVM goes with what is in it.

## MicroVMs

reet makes a [microVM](reet-microvms.md) for one session or one Factory pipeline and [destroys it once that is done](reet-microvms.md#a-vm-ends-when-its-work-is-done). The list here is every one reet has a record of, on all your machines, the longest unused first. Each says its machine, whether it is running, shut down or not answering, its project, when it was last used, its disk's size if it is shut down, and what uses it or why it is still there.

Tick the ones to remove and press **Destroy … selected…**. Ticked to begin with are the ones the schedule would take in time. One in use cannot be ticked. reet looks at each again as it destroys it, so one that came into use since is left, and one that could not be destroyed says why on its row. **Work in a microVM that is not on GitHub is lost.** A copied folder's work is brought back first, and the microVM stays if that fails.

The schedule is on unless an owner or admin turns it off. Every day (or 6 hours, or week) it destroys the microVMs reet made that nothing uses and that were last used longer ago than the age you pick (7 days unless changed). It leaves one made by hand, one whose project you kept, and a copied folder's whose work has not come back. One whose stopped Factory pipeline can still be tried again is [shut down with its disk kept](reet-microvms.md#a-vm-ends-when-its-work-is-done) first, and its days count from then. One you have just started again gets 30 minutes for a session to begin, and a machine that is offline is asked at a later run. The first run after an upgrade destroys nothing: it counts what it would take, and says so, which leaves you until the next run to look.

## Worktrees

Each session can work in its own worktree, and they add up. **Scan for worktrees** asks your machines about the worktrees of finished sessions (archived ones included) that are old enough, and sorts what it finds:

| Group | Meaning | What you can do |
| --- | --- | --- |
| Safe to remove | No uncommitted changes, no commits on no branch, no hidden edits, no nested repository. | **Clean** removes the selected ones. Unpushed commits stay on the branch. |
| Needs your review | Uncommitted changes, or another check refuses it. | **Review…** opens the worktree's own dialog: it lists the files, says whether the branch has a pull request, and asks you to tick that the changes will be deleted. |
| Skipped | The machine was offline or couldn't be asked. | Scan again later. |

A clean checks each worktree again on its machine and removes it only if the counts still match what was read, so a change made after the scan is never lost. Bulk clean never removes unsaved work.

Only sessions reet has a record of are listed. A worktree the controller never recorded is not found.

## Clones of projects from GitHub

Maintenance never deletes a repository. The clone reet makes for a project added from GitHub (`~/reet/repos/owner/name`) is removed only when you remove that project and tick **Also delete … from studio**, and only when the machine finds nothing in it that would be lost. A worktree made from the clone keeps it. Removing the session, here or by the scheduled clean-up, removes the worktree but keeps its `reet/…` branch, and that branch keeps the clone too while it has commits that are on no branch of `origin`: push it or delete it, and the clone can go. See [Removing a project from GitHub](projects.md#removing-a-project-from-github).

## Scheduled clean-up

For worktrees. On unless an owner or admin turns it off. On a schedule (every 6 hours, day or week) it does a scan for every account and removes only the **safe** group, for sessions finished longer ago than the age you pick (1 day unless changed). The rest is left for you. Each removal is in Activity, marked automatic, and the page shows the last run's counts.

`REET_MAINTENANCE=off` stops both schedules from starting at all.

## API

- `GET /api/v2/maintenance`: the settings and the last scheduled run of each task, `{worktrees, lastRun, vms, vmsLastRun}`.
- `PUT /api/v2/maintenance/worktrees` and `PUT /api/v2/maintenance/vms` (admin): `{enabled, intervalHours, minAgeDays}`, each optional.
- `GET /api/v2/maintenance/vms`: every microVM, `{items: [{id, name, host, hostId, state, project, usedBy, because, lastUsed, diskBytes, automatic}]}`. One is destroyed with `PATCH /api/v2/sync/agents` `{id, action: "destroy", unused: true}`; without `unused` one that is in use is destroyed too, as on Machines.
- `POST /api/v2/maintenance/worktrees/scan`: `{minAgeDays?}` returns `{items, more}`.
- `POST /api/v2/maintenance/worktrees/clean`: `{items: [{agentId, project, repo, run}]}` (1 to 50) returns each item's outcome.

Scan and clean need an account browser session, like the other terminal routes.

## Session isolation

A session started in a saved git repository always gets a worktree of its own. The controller adds one when the request has none (a project set to "no worktrees" included), so two agents never share a checkout. The run token comes from the request id, so a retried start adopts the worktree it already made. Reopening an earlier conversation (resume) and sessions already inside a reet worktree are left as they are.

A session is never removed from history while its worktree stays behind. Removing it removes the worktree first:

- Nothing unsaved: the worktree is removed at once. Its branch is kept unless its work is already [in main](branch-pruning.md#automation).
- Uncommitted changes: the removal is refused (`worktree_unsaved`) with the changed files and a fingerprint. Only a repeat of the request that confirms those exact changes (`discard`, the counts and the fingerprint) deletes them. The web UI asks with a warning.
- Anything else (the session not yet stopped, unreferenced commits, hidden changes, a nested repository): the removal is refused and the session stays, with nothing lost.
- The machine offline or failing: the removal is refused and the session stays, with its worktree still there. The web offers to remove the session anyway after a confirmation; that leaves the worktree where it is and keeps its branch.

Ending a session with "remove from history" checks and removes its worktree once the machine confirms the session has stopped, then hides the session: the worktree is never left behind. Uncommitted changes are never discarded automatically; that worktree keeps the session in history, where removing it asks you to confirm what would be deleted.
