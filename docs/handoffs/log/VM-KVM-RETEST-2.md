## VM-KVM-RETEST-2: microVM retest on a KVM machine after the fenced restart fix (20 December 2026)

Why. A retest, on PROD_Snicket (a KVM machine enrolled in dev.reet.sh), of reet microVMs after PR 1265 (M, 973aa779):
an agent in a fenced VM restarts itself with the fence's proxy settings, and a machine that refuses a VM says how to
start on the machine itself. Tests A to G of the brief: a project start with no `where`, a folder copy round trip,
Claude in a VM, a too-large VM refused, the refusal when VMs are off and `--on-machine`, `session list` and `end`,
and the proxy settings of the agent in a VM.

Set-up. reet on the machine is dev 1a6d695 (contains M). The agent re-executed itself on the new binary at 17:58:56,
so it was not restarted again. dev.reet.sh updated itself to af19ed7b at 18:02:51 (contains M). The template was made
again at 18:02 with `reet agent vm prepare --agent claude`. The old scratch folder `~/reet-vm-check` was removed. No
earlier test sessions were left (the sessions listed are the owner's own).

### Found 1: a machine's changed capabilities never reached the controller until it reconnected

Test A was refused for minutes after the template was made: "PROD_Snicket cannot run reet microVMs yet. It is still
checking whether it can run VMs." The machine's own check had answered (its `check.json` held no reasons), but the
controller's stored report (`remote_agent_capabilities`, read-only) was the one from the reconnect at 18:02:53 and
never changed. Changing `reet agent vm limits --vms 3` and back did not change it either.

Root cause. The agent re-sends its capabilities every 5 seconds when they change (`consentControl`), but first checks
them against its own feature list (`terminalFeatures`). That list left out `models-refresh-v1`, which the machine
reports whenever the controller agreed it and model listing is allowed. So every update failed the machine's own check
and was dropped without a word: a template made again, VMs turned on or off, limits, terminal access and the lock all
waited for the next reconnect. The handshake is not checked that way, which is why a reconnect always carried the
truth.

Changed. `terminalFeatures` lists `models-refresh-v1` when it was agreed. `TestModelsRefreshCapabilityFollowsTheControllerAdvertisement`
now checks the capabilities against the machine's own list, as the other feature tests do, and fails without the fix.

Checked. `go vet` and `go test ./internal/agenthealth`.

Reaches. The machine's reet (the agent), not dev.reet.sh or the template: it takes effect on a machine once it runs a
reet with this change.

### Found 2: status did not say which reet the template holds

Step 2 asks that the template line say it holds this reet. It said "made 2026-12-20 18:02, with Claude Code and no
--setup script": prepare kept the agent and the setup script but not the reet, and the build's own "installed reet
dev (1a6d695…)" line is gone once it ends. `dev` alone names no build, so the commit has to be kept too.

Changed. prepare keeps `templateReet`, the line `reet version` gives without "reet " (the host's own binary, which is
the one copied in). status says "with reet dev (…), Claude Code and …", and when the machine runs another reet, "This
machine runs reet …: reet agent vm prepare makes a template with it." A template made before this says no reet, as
before. Tests: `TestAgentVMStatusSaysWhenTheTemplateWasMade` (both lines) and the prepare test (that it is kept); the
test binary's version is pinned in `TestMain`, since asking it would run the suite again.

Reaches. The machine's reet; the line appears after the next `prepare` with a reet that has it. Not checked live: the
template here was left as dev 1a6d695 made it, rather than made again with a branch build.

### Found 3: a clone into a fenced VM never used the proxy

After the controller was restarted (so the machine reconnected and its report was current), test A made a VM, the VM
enrolled, and the start failed: "Couldn't clone eyupio/reet.sh on vm-0928.PROD_Snicket." (and again on vm-0c80). The
VM's `egress.log`, copied before the VM was removed, had dev.reet.sh and the relay spliced and no github.com at all:
the clone never asked the proxy.

Root cause. The agent in a fenced guest has the fence's proxy settings (since M it restarts itself with them), but the
git and gh it runs for a clone, a fetch or a repository list are given an environment of HOME, PATH and LANG only
(`gitEnvironment`), plus the handed GitHub sign-in. So they went direct, and a fenced guest has no network device.
Sessions were not affected: `HandedEnv` adds `vmhost.FenceEnv` to an agent's environment.

Changed. `networkGitEnv` and `ghEnvironment` add `vmhost.FenceEnv` in a fenced guest (`guestFenceEnv`).
`TestGitAndGHInAFencedGuestGoOutByTheProxy` fails without it. `go vet` and `go test ./internal/terminalhost`.

Reaches. The reet in the VM template: a VM runs the template's reet.

### Found 4: a template had Claude Code but not the adapter a Claude session runs through

With fix 3 in the template (made with a build of this branch, `dev-retest`), A cloned through the proxy (github.com
spliced in `egress.log`) and then failed: "reet made the reet microVM vm-1e04.PROD_Snicket, but the session could not
start in it. … cannot find the adapter its chat needs (claude-agent-acp) on its PATH."

Root cause. A session's Claude is a structured chat, which reet runs through `claude-agent-acp`
(`acpagent.ClaudeCandidate`). `claudeSetup` installed only the Claude CLI. The adapter is an npm package that needs
Node.js 22 or later, and Ubuntu 24.04's is 18.

Changed. `claudeSetup` also installs Node.js from nodejs.org's `latest-v22.x` (the tarball checked against its
SHASUMS256) and `@agentclientprotocol/claude-agent-acp@` at `ClaudeCandidate.MinVersion`, the version reet's chat
controls were measured with. `TestAgentVMPrepareHandsOverWhatTheOwnerAsked` checks both and fails without them.

Reaches. The template, once made again with a reet that has this.

### Found 5: a chat in a fenced VM was started without the proxy (a regression from M)

With fixes 3 and 4 in the template, A started ("Started … in a reet microVM") but the chat stayed "working" and never
answered. The VM's `egress.log` had dev.reet.sh, the relay and github.com, and no request to Anthropic at all.

Root cause. A chat adapter's environment is an allowlist (`acpagent.minimalEnvironment`): the base names, the kind's
`EnvAllowlist`, and whatever `withHanded` adds for what the VM was handed (`terminalhost.HandedEnv(os.Environ())`).
`HandedEnv` adds only names the environment lacks. Before M the agent in a fenced guest lacked the proxy settings, so
they were handed and allowed through. Since M it restarts itself with them, so `HandedEnv` hands none of them, and the
allowlist then drops them: the adapter starts with no proxy and goes direct. With nothing handed at all, `withHanded`
returned at once, so a fenced VM with no sign-ins had the same fault before M.

Changed. `withHanded` lets `vmhost.FenceEnv`'s names through in a fenced guest, handed or not.
`TestAChatAgentInAFencedGuestIsAllowedTheProxy` fails without it (both with a sign-in handed and with none).

Reaches. The reet in the VM template.

### Results so far

The template is made with a build of this branch (`reet dev-retest (bcab271f…)`), as `/tmp/retest/reet agent vm
prepare --agent claude`; the machine's own reet stays dev 1a6d695. After each template, the controller was restarted
(the owner allowed it) so the machine reconnected and its report was current, which Found 1 otherwise holds back.

- A: a project start with no `where` goes to a VM, clones through the proxy (github.com spliced), and the chat
  connects ("Started … in a reet microVM"). Its first reply: "Failed to authenticate. API Error: 401 OAuth access token
  is invalid." The proxy swapped `CLAUDE_CODE_OAUTH_TOKEN` into each request to api.anthropic.com (`egress.log` names
  the key), so the stored value is what Anthropic refuses: the owner must set it again. The network command waits on
  that.
- B, C, G: wait on the sign-in.
- D: PASS. `reet agent vm limits --cpus 33`, `--memory-mib 70000`, `--disk-gib 600` are each refused with the range
  ("CPUs must be from 1 to 32, not 33") and the limits stay 2 VMs, 2 CPUs, 4096 MiB, 20 GiB. No start can ask for a size:
  limits are the owner's, for every VM. Not refused: limits above what the machine has (32 CPUs on this 12-CPU machine).
- E: PASS. With `reet agent vm off`: "VMs are off on PROD_Snicket. Turn them on there with reet agent vm on to start in
  a reet microVM. To start on PROD_Snicket itself, run the command again with --on-machine. Nothing was started." Then
  `--on-machine` started on PROD_Snicket (with opencode: the machine's own claude-agent-acp is 0.93.0, older than reet
  needs, which is the machine's and not reet's). VMs turned on again.
- F: list and end work (`reet agent session end aa6075ad` ended the session and the list no longer had it). To be
  repeated with the sessions from A to C.

### Not checked

- B, C, G and the command in A, until the Claude sign-in handed to VMs is set again.

### Continuing in a new session

Start it locally on PROD_Snicket, in `/root/reet`: the retest needs `/dev/kvm`, the live agent, the controller in
`/root/PROD_reet` and each VM's logs. The prompt:

```
Continue KVM retest 2 on PROD_Snicket (this machine, KVM, enrolled in dev.reet.sh, which runs from /root/PROD_reet).
Read docs/handoffs/log/VM-KVM-RETEST-2.md on branch claude/kvm-retest-2-20261220 first: it holds the brief's tests
A to G, the five fixes and the results so far. AGENTS.md rules apply. Never read, print, store or pass a real key or
token; never ask for one in chat.

State:
- PR #1271 (that branch) holds the five fixes. Babysit it: fix real failures; terminal-phone is a known flaky
  browser suite (docs/handoffs/flaky-tests.md). Merge when every check is green, and do not bypass protection.
- The VM template was built from the branch (/tmp/retest/reet, "dev-retest"); the machine's reet is dev 1a6d695.
  After the merge and a dev binary release: reet upgrade --version dev, then reet agent vm prepare --agent claude;
  reet agent vm status must name the new reet in its Template line.
- Until a reet with fix 1 runs on the machine, its changes reach the controller only on reconnect. After any template
  or VM on/off change, wait for ~/.reet/vms/check.json, then: cd /root/PROD_reet && docker compose restart reet
  (the owner allowed this). Never restart reet-agent.service: it kills the owner's live chats.
- Read a session's replies read-only from /root/PROD_reet/data/reet.db (terminal_chat_events), only for sessions you
  started, masking anything key-shaped.
- Blocked: Anthropic rejects the handed CLAUDE_CODE_OAUTH_TOKEN (401). Ask me to run claude setup-token and
  reet agent vm signin set CLAUDE_CODE_OAUTH_TOKEN myself, then rerun A (with curl -sI https://github.com) and G
  (the agent's proxy variable names and the proxy address only), then B (folder copy round trip via the project
  "reet"), C, and F with those sessions.
- Leftovers to end in F: VM vm-3fbf (session 0648e0f2) and the on-machine session c44acca9. Delete any reet/vm-*
  branch the retest makes in /root/reet.
- Do not touch the stash "lucid-bohr staged vm-fence-checks.sh edit"; it is the owner's.

Fix failures at the root on that branch with a test that fails without the fix, run go vet and go test on what you
touched, push after every commit, and keep the handoff entry current. Finish with one summary: each test's result,
each fix with its commit, the branch, and what is still open.
```
