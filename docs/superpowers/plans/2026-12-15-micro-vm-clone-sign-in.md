# A VM's clone uses the GitHub sign-in it was handed: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A clone, a fetch and a repository listing on a VM use the `GH_TOKEN` its host handed it, and a VM with no
GitHub sign-in can still clone a public repository.

**Architecture:** The guest already holds its sign-ins in `/run/reet/signins.json` (memory, 0600, its user's). The
machine side reads `GH_TOKEN` from that file on every use and adds it to the environment of the gh and git calls that
reach github.com, which is otherwise bare. Nothing else changes for a machine that has no such file. A VM is known by
its channel's device; only there does a failed `gh auth status` go on to try the clone.

**Tech Stack:** Go (`internal/terminalhost`, `internal/vmhost`, `internal/scan`, `internal/api`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (part 1 "Sign-ins", part 2 "With no GitHub
sign-in in the template it says only a public repository can be cloned and nothing can be pushed").

## Global Constraints

- A sign-in's value is never an argument of a process, and never in an error, a log, an event or a test's output.
- A handed sign-in is kept in memory only: read from the file on each use, cached nowhere, written nowhere.
- Only the name `GH_TOKEN` is read. An ambient `GH_TOKEN` in the agent's own environment still reaches nothing.
- An ordinary machine (no VM channel device, no file) behaves exactly as before; its tests stay as they are.
- British spelling, plain words, no em dashes; doc lines at most 120 characters; commit subjects imperative, no prefix.

## Review Focus

1. The file is another user's, a symlink, group- or world-readable, not JSON, or holds a value that is not one line:
   nothing is read from it and the call goes on as if there were none. (Task 1 test.)
2. The agent's own environment has `GH_TOKEN`: it reaches neither gh nor git, with or without the file. (Task 1 test.)
3. A VM with no sign-in asked for a private repository: answers `not_signed_in`, nothing is left on disk. (Task 2 test.)
4. A VM with no sign-in whose clone fails for another reason (no network): answers `failed`, not `not_signed_in`.
   (Task 2 test.)
5. An ordinary machine that is signed out: still refused before git runs. (Existing `TestCloneRepoRefusesWhenSignedOut`.)

---

### Task 1: gh and git on a VM see the handed GH_TOKEN

**Files:**
- Modify: `internal/vmhost/signins.go` (two constants), `internal/scan/agent_vm.go` (use them as the flag defaults)
- Create: `internal/terminalhost/handed_signins.go`, `internal/terminalhost/handed_signins_test.go`
- Modify: `internal/terminalhost/repo_clone.go` (`ExecGH`), `internal/terminalhost/repo_list.go` (`ExecGHList`),
  `internal/terminalhost/gh_credentials.go` (`networkGitEnv`)
- Test: `internal/terminalhost/handed_signins_test.go`, `internal/terminalhost/repo_clone_test.go` (`TestExecGH`)

**Interfaces:**
- Produces: `vmhost.SignInsFile = "/run/reet/signins.json"`, `vmhost.GuestPort = "/dev/virtio-ports/reet.0"`;
  in `terminalhost`: `var handedSignInsFile = vmhost.SignInsFile`, `var vmGuestPort = vmhost.GuestPort`,
  `func handedSignIn(name string) string`, `func inVM() bool`, `func ghEnvironment() []string`.

- [ ] **Step 1: Write the failing tests** in `handed_signins_test.go`:
  - helper `handed(t, content string, mode os.FileMode) string` writes a temp file and points `handedSignInsFile` at
    it for the test (restored by `t.Cleanup`).
  - `TestAHandedSignInIsRead`: file `{"GH_TOKEN":"handed","OTHER":"x"}` at 0600 → `handedSignIn("GH_TOKEN") ==
    "handed"`; no file → `""`.
  - `TestAHandedSignInIsReadOnlyFromThisUsersPrivateFile`: table of mode 0644, mode 0640, a symlink to a good file,
    `not json`, `{"GH_TOKEN":"two\nlines"}`, `{"GH_TOKEN":""}`, a directory → `""` each.
  - `TestGitThatReachesGitHubCarriesTheHandedSignIn`: with the file, `networkGitEnv()` is
    `["GIT_TERMINAL_PROMPT=0","GH_TOKEN=handed"]`; with `t.Setenv("GH_TOKEN","ambient")` and no file it is
    `["GIT_TERMINAL_PROMPT=0"]` (`TestNetworkGitEnvDisablesPrompt` stays).
  - extend `TestExecGH`: after the existing loop, point the file at `{"GH_TOKEN":"handed"}` and assert the fake gh's
    output has the line `GH_TOKEN=handed` and no line `GH_TOKEN=secret`. Same for `ExecGHList` in a new
    `TestExecGHListCarriesTheHandedSignIn`.
- [ ] **Step 2: Run** `go test -count=1 -run 'Handed|TestExecGH|NetworkGitEnv' ./internal/terminalhost/` —
  Expected: build failure, `handedSignInsFile` undefined.
- [ ] **Step 3: Implement.** `handedSignIn`: `os.Lstat` the file; it must be a regular file, `ownedByCurrentUser`,
  permission bits exactly 0600 or 0400, at most 512 KiB; `os.ReadFile`, `json.Unmarshal` into `map[string]string`;
  return the value only when `vmhost.ValidSignIn(name, value) == nil`; every other case returns `""` and says
  nothing. `inVM`: `os.Lstat(vmGuestPort)` succeeds. `ghEnvironment`: `gitEnvironment(os.Environ())` plus
  `GH_TOKEN=<handed>` when there is one; `ExecGH` and `ExecGHList` use it. `networkGitEnv` appends the same pair.
  The two `vmhost` constants replace the literals in `runVMTakeSignIns`'s flags.
- [ ] **Step 4: Run** the Step 2 command, then `go test -count=1 ./internal/terminalhost/ ./internal/vmhost/` and
  `go test -count=1 -run 'VM' ./internal/scan/` — Expected: ok.
- [ ] **Step 5: Commit** "Give gh and git on a VM the GitHub sign-in it was handed".

### Task 2: a VM with no GitHub sign-in clones a public repository

**Files:**
- Modify: `internal/terminalhost/repo_clone.go` (`CloneRepo`), `internal/api/folder_projects_github.go` (the VM's
  `not_signed_in` sentence)
- Test: `internal/terminalhost/repo_clone_test.go`, `internal/api/vm_clone_test.go`
- Create: `docs/handoffs/log/MICRO-VM-11.md`, `changelog.d/vm-clone-sign-in.md`; modify `docs/projects.md` (one
  sentence after "so use `gh auth login`"), `docs/handoffs/log/MICRO-VM-10.md` is left alone.

**Interfaces:**
- Consumes: `inVM()`, `vmGuestPort` from Task 1.

- [ ] **Step 1: Write the failing tests.** In `repo_clone_test.go`, helper `asVM(t)` points `vmGuestPort` at an
  existing temp file; `signedOut` is the gh stand-in of `TestCloneRepoRefusesWhenSignedOut`.
  - `TestAVMWithNoSignInClonesAPublicRepository`: `asVM`, `CloneRepo` with `signedOut` → `Reason == ""`, `Dir` is
    `<repos>/o/r`, marked.
  - `TestAVMWithNoSignInIsToldSoForAPrivateRepository`: `asVM`, `f.onClone` returns
    `"fatal: could not read Username for 'https://github.com': terminal prompts disabled"` and an error →
    `not_signed_in`, and `<repos>/o` is missing.
  - `TestAVMWithNoSignInWhoseCloneFailsOtherwiseSaysFailed`: `asVM`, `f.onClone` returns `"fatal: unable to access"`
    and an error → `failed`.
  - `TestCloneRepoRefusesWhenSignedOut` stays unchanged (no `asVM`): still `not_signed_in` with no git call.
  In `vm_clone_test.go`, change the expectation of the test that asserts the `not_signed_in` sentence to:
  `vm-XXXX has no GitHub sign-in that can read o/r. Give HOST's VMs one with reet agent vm signin set GH_TOKEN there,
  then try again.` (HOST is the fixture host's name; keep the rest of that test as it is.)
- [ ] **Step 2: Run** `go test -count=1 -run 'AVMWithNoSignIn|SignedOut' ./internal/terminalhost/` and the changed api
  test — Expected: the three new tests fail with `not_signed_in` where success, or `failed`, is wanted; the api test
  fails on the sentence.
- [ ] **Step 3: Implement.** In `CloneRepo`, a failed `gh auth status` that is neither gh missing nor a timeout
  answers `not_signed_in` unless `inVM()`; in a VM it sets `signedOut` and goes on. After a failed clone, `noAccess`
  answers `not_signed_in` when `signedOut`, `no_access` otherwise. Update `CloneRepo`'s doc comment (one sentence).
  In `runClone`, reword the VM sentence as the test has it.
- [ ] **Step 4: Run** `go test -count=1 ./internal/terminalhost/` and
  `go test -count=1 -run 'VM|Clone|FolderProject' ./internal/api/` — Expected: ok.
- [ ] **Step 5: Write** the handoff entry, the changelog fragment and the `docs/projects.md` sentence; commit
  "Let a VM with no GitHub sign-in clone a public repository".

## Closing checks

- `go vet ./...` — Expected: no output.
- `gofmt -l internal cmd` — Expected: no output.
- `GOOS=darwin go build ./...` — Expected: no output.
- `go test -count=1 ./internal/terminalhost/ ./internal/vmhost/ ./internal/terminalagent/ ./internal/scan/` — ok.
- `go test -count=1 -run 'VM|Clone|FolderProject|Sync|Terminal' ./internal/api/` — ok.
- `awk 'length > 120' docs/handoffs/log/MICRO-VM-11.md changelog.d/vm-clone-sign-in.md` — Expected: no output.
