# VM-TEMPLATE-REBUILD-1: the machine keeps its agents in its template, and reet says and fixes what is missing

## What changed

- **By itself.** While VMs are on and the machine can host them, its agent's VM report (`vmHostReport`) compares the
  agents this machine has that reet can install with the template's (`vmMissingAgents`). When one is missing it runs
  `reet agent vm prepare --config PATH` as a command of its own, in the background (`vmRebuilder`): one at a time,
  and after a failure not again by itself for an hour, then doubling up to a day. A template made with a `--setup`
  script is left alone: reet keeps no copy of the script.
- **Reported.** New negotiated feature `vm-agents-v1`: `VMHost` carries `agents`, `lacks`, `rebuilding` and
  `rebuildFailed`; `Capabilities.VMTemplate` says the machine makes its template again when asked. The machine strips
  them for a controller without the feature (`vmHost` in `internal/agenthealth/agent.go`).
- **One click.** New request `vm_template` / `vm_template_result` (`internal/terminalproto/vm_template.go`): the
  machine begins a rebuild at once, whatever an earlier failure, and answers; a `--setup` template is refused with
  the command to run. Controller: `Broker.RebuildVMTemplate`, and `PATCH /api/v2/sync/agents` with
  `action: "template"` (`rebuildVMTemplate` in `internal/api/sync_control.go`, signed-in browser only, recorded as
  `vm-template`). A locked machine refuses it.
- **Machines page.** The VM block names the template's agents, says which of the machine's it lacks, why the last
  rebuild failed, offers "Add them now" (where the machine has vm-agents-v1 and the account can write) and always
  shows `reet agent vm prepare` to run on the machine.

Tests: `internal/scan/agent_vm_agents_test.go`, `internal/agenthealth/vm_copy_test.go`,
`internal/api/vm_template_test.go`, the answer lists in `lock_test.go` and `private_link_test.go`,
`web/src/lib/vmHost.test.mjs`, `web/tests/machine-vm-host.e2e.mjs`.

## Open

- The start dialog still finds out after the VM is made when the template lacks the chosen agent (it says so and
  offers another). With the rebuild that window is short, but it could check `vmHost.agents` first.
- The rebuild only runs while the machine's agent reports to a controller.
