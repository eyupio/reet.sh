## MICRO-VM-23: VM only machines (16 December 2026)

Why. The design's "VM only" (`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, the template and
start sections): a machine's owner can make it refuse to start an agent on the host, so agents there are always
contained in a VM. It is enforced on the machine, whatever the controller asks. No separate plan file: the slice
is small and follows the spec's three sentences.

What changed.

- Machine setting `vmSettings.Only` (`internal/scan/agent_vm.go`), set with `reet agent vm only on|off`. `only on`
  is refused while VMs are off. `reet agent vm off` leaves it set and says the machine then starts no agent at all.
  `status` shows it.
- Enforcement: `terminalhost.ManagerOptions.HostAgents`, re-read on every start (`hostAgents(config)`; a config
  that cannot be read refuses). `Manager.Create` refuses a create with a tool, `chatHost.openChat` refuses every
  chat (new, reattach, and a switch of mode), both with `terminalhost.ErrVMOnly`. A plain shell or desk has no tool
  and is untouched. A switch of mode is refused in `agentSwitch.claim`, before either side is stopped, so the
  session that runs is not lost to a start that would be refused.
- The refusal travels as `Result{Code: acp_unavailable, Detail: <the sentence>}`, which the controller already
  shows as it is (422 `acp_unavailable`), for a terminal start as for a chat. No new result code.
- Report: `VMHost.Only`, sent only where the new feature `vm-only-v1` was agreed (`agenthealth.vmHost` clears it
  otherwise; `Capabilities.ValidateFor` refuses it without the feature). The feature is in `agreedControlFeatures`,
  the agent's advertised list and the worktree test's list.
- Web: `vmChoice` (`web/src/lib/vmHost.ts`) returns `only` and the line that says the machine insists; Start an
  agent and the From GitHub dialog leave **On the machine** out; the launch bar's Runs slot shows it disabled with
  the reason, and `inMicroVM` ignores an earlier "the machine itself" choice. The Machines card's detail line says
  VM only.

Rulings.

- Agents already running on the host keep running, and a chat the machine resumes by itself after its agent
  restarts is not refused: nothing new is started for anybody, and ending work was not asked for. Cost if wrong: a
  VM-only machine keeps host agents until they end.
- A chat reattach and a switch between terminal and chat are refused, since each starts an agent process on the
  host. Cost: a chat that was running on the host before the switch cannot be reconnected after it drops.
- `only on` needs VMs on, but VMs off does not clear it: the owner said agents are for VMs, so off means none.
- The report says VM only only while VMs are on (there is no report while they are off). The web then shows "VMs
  off" and a start on the machine gets the machine's own sentence.
- The controller has no check of its own: the machine refuses, and the page does not offer the choice.
- The setting is not asked about by `reet agent vm setup`.

Checked. `go test ./internal/terminalhost ./internal/terminalagent ./internal/terminalproto ./internal/agenthealth
./internal/scan`, the feature-list test in `internal/api`, `node --test` for `vmHost` and `launchBar`, `npm run
check`, and the browser suites `vm-start` (a VM-only machine at 1440 px light and 390 px dark), `machine-vm-host`,
`launch` and `launch-options` on a built UI. The Go and unit tests were seen to fail first; the browser case was
written after the change it checks.

Not checked. Nothing ran on a real machine or VM. No test drives a refused terminal start from the controller's
side to the page: the sentence's path is the one chats already use. The Machines card's new sentence and the
launch bar's disabled choice have unit tests only.

Left. Factory and Gaffer starts on a VM-only machine get the machine's sentence, with no check before they try.
A machine set to VM only with a controller from before `vm-only-v1` still shows **On the machine**, and refuses.
