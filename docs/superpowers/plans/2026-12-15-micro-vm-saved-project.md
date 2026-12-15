# A saved project in a reet microVM Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Start an agent offers a reet microVM for a saved project that has a repository on GitHub, preselected, and
the microVM's clone carries that project's settings.

**Architecture:** `POST /api/v2/folder-projects/from-github` takes `like`, the id of a saved project. With it the
machine and the repository are the project's own, and the temporary project made in the VM copies its base branch,
worktree and latest-code settings, agent, model, thinking and starter prompt. The controller already isolates every
agent start in a saved repository in a worktree cut from the project's base branch, so nothing new is asked of the
machine. Start an agent sends `like` when a saved project is started in a microVM and then carries on as it does for a
repository From GitHub.

**Tech Stack:** Go (`internal/api`), Svelte 5 (`web/src/lib`), Playwright suite `web/tests/vm-start.e2e.mjs`.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (Part 2: the choice at start)

## Global Constraints

- British spelling, plain words, no em dashes in UI copy. The start flow says **reet microVM**.
- A VM is never offered as a machine to choose. A start in a VM never falls back to the host.
- YOLO keeps every gate: the VM's project does not copy `DefaultYolo`.
- `web/src/lib/terminal/api.ts` imports `./inflight` only.
- Doc lines are at most 120 characters.

## Review Focus

- A `like` that is another account's project, removed, or on a VM: refused, and no VM is made.
- A saved project with no repository on GitHub: refused by the controller, and the dialog offers no microVM.
- A saved project whose base branch is not the repository's default: the VM's project keeps the saved base.
- The person chose **On the machine**: the start is the one it has always been, and nothing is cloned.
- What the dialog hides in a microVM (other projects in the session, the latest-code choice) comes back on the machine.

---

### Task 1: The controller copies a saved project's settings

**Files:**
- Modify: `internal/api/folder_projects_github.go`
- Test: `internal/api/vm_clone_test.go`

**Interfaces:**
- Produces: request field `like` (string, a folder project id) on `POST /api/v2/folder-projects/from-github`.
  Refusals: 404 `project_not_found` (the store's own), 422 `like_needs_vm` field `like`
  ("A saved project is only cloned afresh for a reet microVM."), 422 `no_github` field `like`
  ("A reet microVM needs a repository on GitHub.").

- [ ] **Step 1: Write the failing tests** in `internal/api/vm_clone_test.go`

  - `TestAVMCloneLikeASavedProjectCarriesItsSettings`: a saved project on studio (`Remote` `acme/site`, base
    `develop`, `WorktreeDefault` `no`, `PullLatest` `yes`, tool `codex`, model `m1`, effort `high`, starter prompt
    `Read the README first.`, `DefaultYolo` true). Post `{"like": id, "vm": true}` with no host and no repo. The clone
    ends `done`; its project is on the VM, `temporary`, origin `acme/site`, base `develop`, and the store's row has
    the same worktree, latest-code, tool, model, effort and starter prompt, and `DefaultYolo` false.
  - `TestAVMCloneLikeAProjectIsRefused` subtests: an unknown id (404 `project_not_found`); a project with no
    repository on GitHub (422 `no_github`); `like` without `vm` (422 `like_needs_vm`). In each, studio is asked for
    no VM.

- [ ] **Step 2: Run them.** `go test ./internal/api -run 'TestAVMCloneLike' -count=1` Expected: FAIL.

- [ ] **Step 3: Implement.** In `folderProjectFromGitHub` read `Like`; when set, read the project with
  `s.st.FolderProjectFor(uid, in.Like)`, refuse as above, and set `in.Host = p.Host` and `in.Repo` to its `Origin`,
  else its `Remote`, before the repository is parsed. `cloneJob` gains `like store.FolderProject`; `saveCloned` copies
  `BaseBranch` (when the saved one is not empty), `WorktreeDefault`, `PullLatest`, `DefaultTool`, `DefaultModel`,
  `DefaultEffort` and `StarterPrompt` when `job.like.ID != ""`.

- [ ] **Step 4: Run.** `go test ./internal/api -run 'VM|Clone|FolderProject' -count=1` Expected: ok.

- [ ] **Step 5: Commit** "Clone a saved project into a microVM with its settings".

### Task 2: Start an agent offers the microVM for a saved project

**Files:**
- Modify: `web/src/lib/terminal/api.ts` (`addFromGitHub` option `like`), `web/src/lib/cloneForStart.ts` (option
  `like`, passed on), `web/src/lib/StartAgentDialog.svelte`
- Test: `web/tests/vm-start.e2e.mjs`

**Interfaces:**
- Consumes: `like` from Task 1.

- [ ] **Step 1: Write the failing section** "a saved project in a microVM" in `web/tests/vm-start.e2e.mjs`: a saved
  project `site` on Studio with `remote: 'acme/site'` and base `develop`, and one, `notes`, with no remote.
  - Choosing `site`: **Runs** is offered with **In a reet microVM** checked. The line reads "reet starts a fresh
    microVM on Studio, clones acme/site from GitHub in it and starts the agent there from develop. Work in
    /home/u/site that isn't on GitHub is not in it. Once its sessions are done reet destroys the microVM, unless its
    clone holds work that isn't on GitHub." "Starts in /home/u/site." is not shown.
  - Start: the from-github request carries `like: <site's id>` and `vm: true`; the session is created on the VM with
    the VM's project.
  - Choosing **On the machine**: "Starts in /home/u/site." is back; Start posts no from-github request and creates
    the session on Studio with `site`.
  - Choosing `notes`: no **Runs** choice, and "A reet microVM needs a repository on GitHub. Choose From GitHub to
    start in one."

- [ ] **Step 2: Build and run it.** Expected: the new section FAILS (no Runs choice for `site`).

- [ ] **Step 3: Implement.** `projectRepo` is the picked project's `origin`, else its `remote`. `vmChoice` is asked
  with `githubVisible || !!projectRepo`. `start()` takes its clone-first branch when `githubVisible || inVM`, sending
  `like: pickedProject.id` and the project's repository for a saved project. While `inVM` on a saved project the
  dialog shows the line above under **Runs** in place of `runs.line`, and hides "Starts in …", the latest-code choice
  and "Also in this session".

- [ ] **Step 4: Run.** `npm run check`; the suites `vm-start`, `start-agent`, `add-project-github`, `launch`, `home`.
  Expected: 0 errors, each exit 0.

- [ ] **Step 5: Commit** "Offer a reet microVM for a saved project in Start an agent".

### Task 3: Notes

- [ ] `docs/handoffs/log/MICRO-VM-19.md` and `changelog.d/vm-saved-project.md`. Commit "Note the saved project slice".
