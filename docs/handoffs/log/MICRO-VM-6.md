## MICRO-VM-6: VMs are left out of where machines are listed, and shown under their host (14 December 2026)

Why. The sixth slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Where VMs
appear"). MICRO-VM-5 let a VM's record exist; this makes every place that lists, counts or acts on machines leave it
out, which had to land before the machine side lets one exist. No VM can exist yet, so nothing a person sees changes.
The plan is `docs/superpowers/plans/2026-12-14-micro-vm-listings.md`.

What changed.

- `store.SyncAgentsFor` returns machines only. `SyncAgentsWithVMsFor` returns every record and is for finding one
  by its id, which may be a VM's: a session's machine name (`machineHost`, `resolvedMachineHost`, `agentMachine`, the
  broker's `machineName`), `controlSyncAgent`, and deleting an account, which must cut its VMs' connections. Every
  other caller keeps `SyncAgentsFor`, so these now have no VMs with no change of their own: the session pickers
  (`GET /api/v2/terminal/machines`), machine health, offline notices, software plans and batches, setup copies and
  saved setups, models, starting a session by machine name, the Factory's machine list and the MCP tools.
- The queries that read `sync_agents` themselves gained `parent_id=''`: the Sync page's machines, Context's count,
  the Skills page's count, a saved setup's new machines, the fence's list, disk pressure, and every count of machines
  that follow the library (`followingAgent`, skill health, deleted names, machines off the protocol, paused hosts,
  the copy a kept skill is read from). A deleted skill is forgotten once every machine confirms; a VM's confirmation
  neither counts nor is waited for.
- Refused for a VM, in the store: its own skill mode (`ErrVMSetting`, "A VM takes its skill mode from its host.",
  409); merging or renaming its name (`MergeRefused`); a place in a software batch (excluded as an unknown machine
  is); a Core addition (`ErrRemoteNotFound`, so its poll has none to advertise).
- A host's skill mode change sets its VMs' in the same transaction. Renaming a host renames its VMs' suffix. Both
  replace what MICRO-VM-5 left: a mode that reached only later VMs, and a stale suffix.
- A host is not renamed when a VM of its would take a name a machine has, or one that is another name for a
  machine (`MergeRefused`, checked with `vmNameFreeTx` as at enrolment): forgetting the VM by that name would
  otherwise remove the machine.
- A host's pause and resume reach its VMs, and a VM made under a paused host starts paused.
- A skill edited inside a VM is not offered as "Use this version" (`SkillBackupsFor`), and asking for it by the
  VM's id is refused before anything is made (`RequestSkillUseVersionFor`, `ErrSkillMachineMissing`).
- `GET /api/v2/sync` answers `vms` beside `agents`, which has none. Machines names a host's VMs under its card
  ("2 VMs" and their names, `vmsOf` and `vmCount` in `web/src/lib/vmHost.ts`), connected or not. A VM has no card.

Checked. Store and controller tests in `store_vm_listings_test.go` and `vm_listings_test.go`, each seen failing
first; the machine filter switched off fails the controller test, and each lookup by id (the three in the
controller, the broker's in `vm_name_test.go`) fails switched back. `vmHost.test.mjs`. The browser suite
`machine-vm-host` (in CI's list) at 390 px and desktop, light and dark; `machines-fleet` and `sync-page` still pass.
`npm run check`, `go vet ./...`, `gofmt`, a macOS build.

Known and left.

- A VM is still named where the thing is about one session or one record: usage by machine, skill activity (its
  skills report writes there), the restore summary's count of enrolments, and the forget route given a VM's full
  name, which removes that VM (`reet_forget_machine` answers that there is no machine with that name; merging is
  refused).
- Machines says only how many VMs a host has and their names. What each is doing, kept VMs and their controls need
  sessions in VMs and the ending slice.
- A project run's precheck and starting a session by name do not find a VM. The slice that starts sessions in VMs
  must read `SyncAgentsWithVMsFor` there.
- A VM can still be paused or resumed alone by its id; nothing in the browser offers it.
- A VM of a host that follows Core gets no library skills, and the fence leaves VMs out, so a controller move does
  not show a kept VM. Both are for the owner to weigh before VMs can be made.

Next. The machine side: the host asks for the code when it starts a VM and hands it over the VM's own channel, and
the guest enrols at first boot. That change adds the changelog fragment for VMs.
