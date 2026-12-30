## VM-LIMITS-1: a machine's VM limits are changed from reet, and how many VMs run is shown before a start (2026-12-27)

Why. A start failed with "This machine runs at most 2 VMs at once and 2 are running." Nothing had said so before, and
the limit could only be changed on the machine.

What changed.

- **Feature `vm-limits-v1`.** `VMHost.Running` is how many VMs hold a place, counted by `vmhost.Host.Running`, which is
  what `room` refuses a start by, so the two cannot differ. `Capabilities.VMLimits` offers `vm_limits` /
  `vm_limits_result` (`internal/terminalproto/vm_limits.go`). A limit left at 0 stays as it is.
- **The machine decides.** `vmSetLimits` (`internal/scan/agent_vm.go`) is behind both the command and the request, with
  the same bounds and refusals. The request needs terminal access and VMs on; a locked machine refuses it. A controller
  with terminal access could already run the command in a shell, so this gives it nothing new.
- **Controller.** `PATCH /api/v2/sync/agents` with `action: "limits"` and `limits` (signed-in browser only, recorded as
  `vm-limits` with what was asked).
- **Web.** `vmUse` and `vmFullLine` (`web/src/lib/vmHost.ts`) word it for the Machines row and card, the Start page's
  machine cards, `RunsChoice` and the launch bar. A full machine is a warning, not a block: the count can be some
  seconds old. The form sends only what was changed.

Open.

- MCP and `reet agent session start` do not warn of a full machine beforehand; they pass on the machine's refusal.
- Factory still counts places from the VMs' records (`pipelineVMs.Free`), not `VMHost.Running`.
- Not run against a real KVM host.
