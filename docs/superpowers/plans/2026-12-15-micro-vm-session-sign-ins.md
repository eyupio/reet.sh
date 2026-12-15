# A VM's sessions hold the sign-ins it was handed: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An agent started in a VM, in a terminal or as a chat, has the keys and tokens the VM's host handed it in its
environment, and can push to GitHub with a handed `GH_TOKEN`.

**Architecture:** A pane's environment is the tmux server's, set when the service started, plus `-e` entries, which
are arguments. So a terminal agent in a VM is started through reet itself (`reet session-env -- <agent argv>`), which
reads the guest's sign-ins file, adds what the environment does not already set, and becomes the agent. A chat agent
is given the same additions in its base environment and allowlist. With `GH_TOKEN` handed, the additions also name
gh as git's credential helper for github.com, as environment (`GIT_CONFIG_*`), so nothing is written to the guest.

**Tech Stack:** Go (`internal/terminalhost`, `internal/terminalagent`, `cmd/reet`).

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` (part 1 "Sign-ins"; VMs are for agent
sessions only).

## Global Constraints

- A sign-in's value is never an argument of a process, and never in an error, a log, an event or a test's output.
- Read from the file at each session start; cached nowhere, written nowhere.
- A handed name never replaces a variable the session already has (`PATH`, `HOME`, a key the service was given).
- An ordinary machine (no VM channel device) starts sessions with exactly the arguments and environment it did.
- Plain shells are not wrapped: VMs are for agent sessions.
- British spelling, plain words, no em dashes; doc lines at most 120 characters; commit subjects imperative, no prefix.

## Review Focus

1. An ordinary machine: `new-session` arguments are byte for byte what they were. (Existing
   `TestManagerLaunchAppendsPresetAfterEnvironment`, unchanged.)
2. A VM handed nothing (no file): the agent still starts, with its environment unchanged. (Task 2 test.)
3. A handed name the environment already sets is not replaced. (Task 1 test.)
4. The agent's own arguments (a prompt with quotes, `--`, newlines) reach it unchanged through the wrapper. (Task 2.)
5. A chat agent whose spec allows no key (Codex) still gets the handed names. (Task 3 test.)

---

### Task 1: the additions a VM's session is given

**Files:** modify `internal/terminalhost/handed_signins.go`, `internal/terminalhost/gh_credentials.go`; test
`internal/terminalhost/handed_signins_test.go`.

**Interfaces (produced):**
- `func handedSignIns() map[string]string`: every valid value in the file (`handedSignIn(name)` becomes a lookup).
- `func HandedEnv(env []string) []string`: `NAME=value` for each handed name `env` does not set, sorted by name; and,
  when `GH_TOKEN` is among those added, gh is found and `env` sets no `GIT_CONFIG_COUNT`:
  `GIT_CONFIG_COUNT=1`, `GIT_CONFIG_KEY_0=credential.https://github.com.helper`,
  `GIT_CONFIG_VALUE_0=!'<gh>' auth git-credential` (the value `ghCredentialArgs` already builds).

- [ ] Tests: `TestHandedEnvAddsWhatTheSessionLacks` (file `{"GH_TOKEN":"g","ANTHROPIC_API_KEY":"a","PATH":"/x"}`,
  env `["PATH=/bin","HOME=/h"]`, a fake gh on `PATH` via `t.Setenv` → exactly
  `ANTHROPIC_API_KEY=a, GH_TOKEN=g, GIT_CONFIG_COUNT=1, GIT_CONFIG_KEY_0=…, GIT_CONFIG_VALUE_0=!'<gh>' auth
  git-credential`); `TestHandedEnvLeavesGitSettingsThatAreThere` (env has `GIT_CONFIG_COUNT=2` → no `GIT_CONFIG_*`
  added); `TestHandedEnvIsNothingWithoutAFile`; one that real git, run with the additions, answers
  `git config --get credential.https://github.com.helper` with the helper.
- [ ] Run: `go test -count=1 -run 'HandedEnv' ./internal/terminalhost/` → FAIL (undefined). Implement. → ok.
- [ ] Commit "Work out what a VM's session is given from its sign-ins".

### Task 2: a terminal agent in a VM starts through reet

**Files:** create `internal/terminalhost/session_env.go`; modify `internal/terminalhost/manager.go` (`Create`),
`cmd/reet/main.go` (dispatch), `internal/terminalhost/pane_log_test.go` (`TestMain` answers the new subcommand);
test `internal/terminalhost/session_env_test.go`.

**Interfaces (produced):**
- `const SessionEnvCommand = "session-env"`.
- `func RunWithHandedEnv(args []string) error`: `args` is `["--", program, arg...]`; it replaces this process with
  `program` (absolute path required), arguments unchanged, environment `os.Environ()` plus `HandedEnv` of it. It
  returns only when it could not.
- `func (m *Manager) sessionArgv(argv []string) []string`: on a VM (`inVM()`) with a non-empty argv and a findable
  reet binary (`paneLogBinary`), `[reet, "session-env", "--", argv...]`; otherwise argv unchanged.

- [ ] Tests: `TestASessionOnAVMStartsThroughReet` (with `asVM`, `Create` of a Claude launch gives new-session
  arguments ending `reet, "session-env", "--", agent, "--model", "sonnet", "--", prompt`);
  `TestAPlainShellOnAVMIsNotWrapped`; the existing ordinary-machine test unchanged;
  `TestRunWithHandedEnvBecomesTheProgram` (run the test binary as `session-env -- /bin/sh -c 'printf …'` with the
  file path given to the child by `REET_TEST_SIGNINS`, read only in `TestMain`: output shows the handed name, an
  argument with quotes and a newline arrives unchanged, and `PATH` is not replaced); and the same with no file.
- [ ] Run → FAIL, implement, → ok. Run `go test -count=1 ./internal/terminalhost/` → ok; `go build ./...`.
- [ ] Commit "Start a VM's terminal agents with the sign-ins the VM was handed".

### Task 3: a chat agent in a VM is given the same

**Files:** modify `internal/terminalagent/chat.go`, `internal/terminalagent/chat_registry.go`; create
`internal/terminalagent/chat_handed.go` and its test.

**Interfaces:** `func handedChatEnv(spec acpagent.Spec, env []string) (acpagent.Spec, []string)`: `env` plus
`terminalhost.HandedEnv(env)`, and a copy of `spec` whose `EnvAllowlist` also names each addition. Both
`acpagent.Options` constructions use it for `Agent` and `BaseEnv`.

- [ ] Test `TestAChatAgentOnAVMIsAllowedWhatItWasHanded`: with a sign-ins file (through an exported test hook in
  `terminalhost`, see below) and Codex's spec, the returned allowlist holds the handed names and the original spec's
  slice is not changed; with no file, spec and env come back as given.
- [ ] `terminalhost` gains `func SetHandedSignInsFileForTest(path string) (restore func())` in an `export_test`-style
  file only if the package's tests cannot otherwise set it; if a non-test file is needed, name it plainly and keep
  it one line.
- [ ] Run → FAIL, implement, → ok. Commit "Give a VM's chat agents the sign-ins the VM was handed".

### Task 4: notes

- [ ] `docs/handoffs/log/MICRO-VM-12.md`, `changelog.d/vm-session-sign-ins.md`; commit "Record sessions in a VM
  holding its sign-ins".

## Closing checks

- `go vet ./...`, `gofmt -l internal cmd`, `GOOS=darwin go build ./...` → no output.
- `go test -count=1 ./internal/terminalhost/ ./internal/terminalagent/ ./internal/acpagent/ ./cmd/...` → ok.
- `awk 'length > 120' docs/handoffs/log/MICRO-VM-12.md changelog.d/vm-session-sign-ins.md` → no output.
