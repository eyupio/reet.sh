## MICRO-VM-12: a VM's sessions hold the sign-ins it was handed (15 December 2026)

Why. The twelfth slice of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`. A VM is handed its
sign-ins into `/run/reet/signins.json` (MICRO-VM-3) and reet's own gh and git calls read them (MICRO-VM-11), but an
agent started there had none of them: no API key for its CLI, no token to push with. MICRO-VM-7 and MICRO-VM-11 both
left this owed. The plan is `docs/superpowers/plans/2026-12-15-micro-vm-session-sign-ins.md`.

What changed.

- `HandedEnv` (`internal/terminalhost/handed_signins.go`) is what a session on a VM is given on top of its
  environment: each handed name the environment does not already set. A session's own variables are never replaced.
  With `GH_TOKEN` among them it also names gh as git's credential helper for github.com, as environment
  (`GIT_CONFIG_COUNT`, `GIT_CONFIG_KEY_0`, `GIT_CONFIG_VALUE_0`), so a push from the session works and nothing is
  written in the guest. Settings the environment already gives git that way are left alone.
- A terminal agent on a VM is started through reet: tmux is given `reet session-env -- <the agent's own arguments>`
  (`handedArgv`, `RunWithHandedEnv` in `internal/terminalhost/session_env.go`; dispatched in `cmd/reet/main.go`, not
  in the help). A pane's environment is the tmux server's, fixed when its service started, and anything added at a
  session's start (`new-session -e`) would be an argument. reet reads the file at that moment, adds `HandedEnv` and
  replaces itself with the agent, whose arguments are unchanged.
- A chat agent on a VM gets the same additions in its base environment, and its kind's allowlist is widened by
  exactly those names for that start (`withHanded` in `internal/terminalagent/chat_handed.go`), at both places a chat
  agent is started. The kind's own list is not changed, so a variable in the agent's own environment is still kept
  out.
- An ordinary machine starts every session with the arguments and environment it did. A plain shell is not wrapped
  anywhere: VMs are for agent sessions.

Checked. Tests written first and seen to fail: the additions are the handed names the session lacks, sorted, with the
helper when `GH_TOKEN` is handed; a name the session has is not replaced; git settings already in the environment are
left; no file gives nothing; real git, run with the additions, answers the helper from the environment alone; on a VM
an agent's `new-session` arguments are reet, the fixed words and the agent's own; a plain shell there is not wrapped;
the existing ordinary-machine launch test is unchanged and passes; the hidden command, run for real, becomes the
program with the handed name set, `PATH` not replaced and an argument with quotes and a newline unchanged, also with
no file; it refuses what is not `-- /absolute/program`; a chat agent's allowlist gains the handed names and the kind's
own list does not grow. A fresh review of the whole branch found one serious thing, fixed with a test seen to fail
first: reet's entry point took `--tui` out of the arguments before it dispatched, and Cline is started with `--tui`,
so a Cline terminal session on a VM would have opened reet's own interactive home. `session-env` is now dispatched
before any argument is read as reet's own, and a test runs it through the real entry point. The same review had the
plain-shell test cover a desk pane's shell (it failed with the guard removed), and had the tests of
`internal/terminalagent`, which start real sessions, point the guest's paths away as this package's do. `go vet
./...`, `gofmt`, `GOOS=darwin go build ./...`, and the suites named in the plan's closing checks.

Not checked. No real VM: nothing here has KVM. A real agent CLI started this way with a real key, and a real push
from a session, have not been seen.

Known and left.

- The start dialog still says no sign-in was found for an agent whose key was only handed: the machine's account
  reading (`internal/agentaccounts`) reads the agent's own environment, taken once, and Claude's reads no key from
  any environment. A start is still offered. The web choice can say it from the names a host reports.
- A value set on the host after a VM started reaches that VM's next start, not its running sessions.
- Every handed name reaches every agent started on the VM, whatever its kind. The owner names them for the machine's
  VMs, and a session there can read the file anyway: it runs as the file's owner.
- The two places a chat agent is started each call `withHanded` in one line that no test covers.
- A file that itself names `GIT_CONFIG_COUNT` or `GIT_CONFIG_KEY_0` beside `GH_TOKEN` gives a session the name twice.
- A program with no `#!` line cannot be started through reet, where tmux's own start ran it. Agent CLIs have one.
- With `GH_TOKEN` handed, gh answers git for github.com before a helper a command names with `-c`.
- A chat keeps its base environment, the handed values in it, in memory for as long as it runs.
- A plain shell on a VM has none of this in its environment.
- A Codex chat with a handed key has not been run against the real adapter: what it does is read from source (see
  "A Codex chat with a handed key" below). Each chat's Codex history is in memory with its login and is lost when
  the VM stops, and a Codex config in `~/.codex` on the VM is not read by such a chat. Where the agent has no
  `XDG_RUNTIME_DIR`, or it is not on a tmpfs, the chat still answers that Codex is not signed in.
- A reet that cannot find its own binary starts the agent without its sign-ins, and says nothing.
- What MICRO-VM-11 left still stands, but for its first item.

After the pull request's first CI run. Two tests of this work's own were wrong and are fixed, each reproduced first.
`TestAPlainShellOnAVMIsNotWrapped` took a desk pane's shell to have a command of its own, which is so only where the
runner's login shell keeps a history; it now names bash, and stops there where bash is not installed.
`TestStartFailsWithQEMUsOwnErrorAndLeavesNothing` (MICRO-VM-1) failed 4 times in 480 under load: the stand-in for
QEMU failed before the stand-in for passt had written its own PID, which the test then reads. The QEMU stand-in now
fails once passt has said it is running; 0 in 480 under the same load. `TestNativeRealBidirectionalTurns` failed
too, for the second time that day, and is in `docs/handoffs/flaky-tests.md`.

A Codex chat with a handed key (a review finding, and the owner's choice to fix it here, in memory only). A VM with
`OPENAI_API_KEY` handed and no `~/.codex` answered "sign in" before the adapter was started. Making the folder would
not have been enough. Read from the sources of the adapter (`@agentclientprotocol/codex-acp` 2.13.0) and of Codex
(0.172.0), neither run: Codex's app-server never takes a key from its environment by itself; the adapter fails the
session with "sign in" unless `DEFAULT_AUTH_REQUEST` tells it to sign in, and with `{"methodId":"api-key"}` it signs
Codex in from `CODEX_API_KEY` or `OPENAI_API_KEY`; Codex then keeps the key in its login folder, in a file unless its
own config says otherwise. A handed key is never written to the VM's disk, so `acpagent.WithKeyLogin` (called by
`withHanded`) gives such a chat a login folder of its own under the runtime folder, `$XDG_RUNTIME_DIR/reet-codex`,
and only when that folder is on a tmpfs, with the request to sign in. Without a handed key, a runtime folder in
memory, or off Linux, nothing changes. Tests, seen to fail first: the adapter is given the folder, the request and
the key and a chat starts with no `~/.codex` (`TestCodexHandedAKeySignsInFromAFolderInMemory`, with the package's
stand-in adapter); a key that was not handed, an empty key, no runtime folder, another agent and a runtime folder on
a disk change nothing (`TestCodexKeyLoginNeedsAHandedKeyAndMemory`); and the handed path reaches it, on a real tmpfs
(`TestACodexChatOnAVMSignsInWithItsHandedKey`).

Next. Keep a destroyed VM's record marked as gone, then the choice at start in the web client.
