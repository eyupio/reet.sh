# Machine maintenance

Housekeeping for your machines, in **Account → Maintenance**. It removes only what you have already saved, and it keeps every branch. Today it has one task, cleaning up worktrees. The page is built so other tasks (log pruning, update warnings) can sit beside it with their own settings and last-run line.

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

On unless an owner or admin turns it off. On a schedule (every 6 hours, day or week) it does a scan for every account and removes only the **safe** group, for sessions finished longer ago than the age you pick (1 day unless changed). The rest is left for you. Each removal is in Activity, marked automatic, and the page shows the last run's counts.

`REET_MAINTENANCE=off` stops the scheduler from starting at all.

## API

- `GET /api/v2/maintenance`: the settings and the last scheduled run.
- `PUT /api/v2/maintenance/worktrees` (admin): `{enabled, intervalHours, minAgeDays}`, each optional.
- `POST /api/v2/maintenance/worktrees/scan`: `{minAgeDays?}` returns `{items, more}`.
- `POST /api/v2/maintenance/worktrees/clean`: `{items: [{agentId, project, repo, run}]}` (1 to 50) returns each item's outcome.

Scan and clean need an account browser session, like the other terminal routes.

## Session isolation

A session started in a saved git repository always gets a worktree of its own. The controller adds one when the request has none (a project set to "no worktrees" included), so two agents never share a checkout. The run token comes from the request id, so a retried start adopts the worktree it already made. Reopening an earlier conversation (resume) and sessions already inside a reet worktree are left as they are.

A session is never removed from history while its worktree stays behind. Removing it removes the worktree first:

- Nothing unsaved: the worktree is removed at once. The branch is always kept.
- Uncommitted changes: the removal is refused (`worktree_unsaved`) with the changed files and a fingerprint. Only a repeat of the request that confirms those exact changes (`discard`, the counts and the fingerprint) deletes them. The web UI asks with a warning.
- Anything else (the session not yet stopped, unreferenced commits, hidden changes, a nested repository): the removal is refused and the session stays, with nothing lost.
- The machine offline or failing: the removal is refused and the session stays, with its worktree still there. The web offers to remove the session anyway after a confirmation; that leaves the worktree where it is and keeps its branch.

Ending a session with "remove from history" checks and removes its worktree once the machine confirms the session has stopped, then hides the session: the worktree is never left behind. Uncommitted changes are never discarded automatically; that worktree keeps the session in history, where removing it asks you to confirm what would be deleted.
