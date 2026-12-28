## NO-YOLO-1: the server can keep reet's YOLO out of a project (28 December 2026)

- `folder_projects.no_yolo`, `noYolo` in the folder-projects API. No page offers it yet: that is the next pull request,
  with the section in `docs/projects.md`, the changelog fragment and the roadmap. Turning it on clears the project's YOLO
  default, and an edit that leaves it out keeps it. The API leaves the field out of its answer when it is off.
- `Store.NoYoloProjectFor` (`internal/store/store_no_yolo.go`) is the one rule: by the project a start names, by folder, by
  what a worktree was made from, and in a microVM by what the VM was made from. The folder half was split out of
  `isolatedProjectAt` as `WorkPlaceFor`, which that still uses. An account with no such project gets one small query.
- The broker asks it (`internal/terminalbroker/project_yolo.go`), beside the account's YOLO check, so every way of
  starting passes it: a create, YOLO turned on in a chat, a reconnect, and a switch between chat and terminal. A request
  already on record is still answered. Turning YOLO off never reads the setting.
- When reet restarts on a machine it brings its chats back on YOLO by itself. The server sees another process connect
  and marks those sessions (`yolo_recheck`). `settleYoloRecheck` puts such a chat on Ask me, with a notice, before the
  next message, steer or shared terminal view. The mark asks only the project's rule, not the account's setting.
- Factory asks as it plans, adds pipelines, changes a run's or a stage's mode, takes an agent's request for YOLO, restarts
  or sends back a stage, switches its worker, and before each launch (`internal/gaffer/outcome_no_yolo.go`). The launch
  check sits after the merge gates, so a merge that starts no agent is not refused. The exception is a pipeline that
  still needs a microVM of its own: it is asked before the VM is made. A finished stage's work is kept.
- Refusals are 409 `project_no_yolo`, or `project_no_yolo_unread` when trying again can help. A start in several projects
  is refused as a whole. Factory's own plan and mode refusals keep their older shape: field `yolo` and the sentence,
  without these codes.
- The person's choices: an agent at work finishes, and its next stage or reconnect on YOLO is refused; only reet's YOLO
  counts, so Codex's "Let Codex decide" stays allowed. Defaults taken: a chat on YOLO can take more messages until
  it stops, goes on by itself on Ask me after a machine restart, and is not moved between chat and terminal.

**MicroVM code touched:** `vmForClone` records what a VM is made from (the saved project and the repository) on its
`vm_making` row, before the host is asked. The VM takes both over as it enrols (`source_project_id`, `source_repo` on its
own row), so it has them even if the host's answer is lost, and still has them when its project is moved or removed. If
the record cannot be saved, no VM is made. The migration fills both for VMs that exist, from their projects. A YOLO start
or pipeline that needs a new VM is refused before the VM is made. Nothing changed in how a VM is woken or removed, or on
the machine's side.

A VM made from a saved project is held to that project's rule, not to another saved project's of the same repository. A
different repository cloned into it later keeps its own project's rule as well.

**Checked:** new tests in `store`, `terminalbroker`, `api` and `gaffer`, on fixtures. Of 64 one-line changes that undo
part of this, 63 made a new test fail; the other changes no result. 13 more after the review all did. `store`,
`terminalbroker`, `gaffer` and `projectrun` passed whole with `-race`. The whole `api` run had one failure
(`TestFolderProjectCreateReadUpdateDelete`, for `noYolo` in an answer where it is off); that was fixed and the YOLO,
microVM, start, clone and enrolment tests run again, not the whole package.

**Not checked:** real agents, machines and microVMs. Whether an agent starts work by itself after a restore, before any
message, was not tried; that would not be caught.

**Known gaps**
- Not covered: a separate copy of the repository made by hand, and YOLO flags typed in a terminal.
- A repository cloned into a folder or VM that exists already is not refused before the clone, only as the agent starts.
- That clone keeps the rule only while its project in the VM is saved in reet: the VM remembers what it was made from, not
  what was cloned into it later. The page's section in `docs/projects.md` must say so.
- A VM made by a repository's name is matched to a project only once reet has learned that project's repository.
- Removing the project from reet removes its rule, also for its VMs, even if the folder is added again.
- After a project moves, its old worktrees match only through a session that named the project.
- A start checked just before the setting is saved can still go through.
- `docs/structured-sessions.md` says a restart asks the account's YOLO setting again. Only the machine's own switch is
  asked. That was so before, and is left for the person to decide.
- Until the page knows the codes, a refused reconnect still offers **Try again**.
