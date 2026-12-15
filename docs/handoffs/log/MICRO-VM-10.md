## MICRO-VM-10: a repository cloned into a new VM (15 December 2026)

Why. The tenth slice of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, and the controller's half of
part 2: "the controller makes the VM, waits for it to enrol, has it clone the repository as a temporary project". A
controller could ask a machine for a VM (MICRO-VM-8) and to destroy one (MICRO-VM-9), and nothing put the two
together. The plan is `docs/superpowers/plans/2026-12-15-micro-vm-clone-into-vm.md`.

What changed.

- `POST /api/v2/folder-projects/from-github` takes `"vm": true`. The clone job it starts is the one the browser already
  uses to clone and then start (`internal/api/folder_projects_github.go`); with `vm` it first asks the machine for a VM
  under a new name (`vm-` and four hex digits), waits up to two minutes for the VM's own agent to connect, and clones
  on the VM (`vmForClone` in `internal/api/folder_projects_vm.go`). The saved project is temporary and its machine is
  the VM, so a session is started on it by the path any machine uses.
- `GET /api/v2/folder-projects/clones/{id}` says the step while such a job runs: `"stage"` is `vm`, `connect`,
  `clone` or `skills`.
- A VM that follows the library (the old skill mode, which a long-standing machine enrolled again by code keeps and
  hands to its VMs) is given up to 45 seconds for its first skills report after the project is saved
  (`vmAwaitSkills`, `SkillReportedFor`). When none comes, the done answer carries `"withoutSkills": true`. A VM of a
  host in any other mode gets no library skills and is not waited for.
- A machine is refused at once (409 `vm_unsupported`) when it is itself a VM or does not offer both to make a VM and
  to end one: a start that fails must be able to remove what it made. A locked machine is said to be locked (409
  `vm_locked`), not offline.
- A failure names its step. When the host said the VM was made and a later step fails (its agent does not connect, it
  cannot clone, the clone fails, the project cannot be saved), the VM is destroyed and its record removed
  (`removeVM`, cut out of the destroy route unchanged). If that fails too, the sentence ends by naming the VM and
  pointing at Machines. A VM the host did not say it made is never removed by name: a host that did not answer in
  time, or whose connection ended after it was asked, gets "may still be there. Look under HOST on Machines."
- Making a VM for a start records the event `vm-make`; removing it after a failed start records `vm-destroy` with why.
- A VM's projects: the project routes know a VM by its name (`machineNames` reads VMs too, as `NAME.HOST`), the
  five-minute clean-up of temporary projects leaves a VM's project alone, and removing a VM's record (alone or with
  its host) deletes its projects (`revokeSyncAgentTx`). A machine's own projects still stay when it is revoked.

Checked. Tests written first and seen to fail (`internal/api/vm_clone_test.go`, `internal/api/vm_projects_test.go`,
`internal/store/store_vm_projects_test.go`): the clone lands on a new VM and the machines are asked exactly for the VM
and then the clone; the step is reported; a machine that cannot is refused with nothing asked, a VM included; a host
that refuses (denied, busy, failed with "already has a VM called") ends the job and no VM is ended; a VM that never
connects, and one whose clone fails, are destroyed and forgotten with no project saved; a VM that cannot be removed is
named and stays on record; two clones of one repository are two VMs; a VM's project is listed under its name, left by
the sweep, and gone with its VM; the skills wait ends on a report, runs out and says so, and is skipped where the
VM gets none; a locked host is refused as locked with nothing asked. Two more, each seen to fail with its safeguard
switched off: a host that never answers is left alone, and a server that closes mid-clone asks the host nothing more.
A fresh review of the whole branch found three things, each fixed with a test seen to fail first: a host whose
connection ended after it was asked was worded as offline with its VM left unnamed; the skills wait had been left
out on a wrong reading of which hosts follow the library; and a VM with no GitHub sign-in was told to run a command
on a VM that no longer existed. `go vet ./...`, `gofmt`, and the suites named in the plan's closing checks; the new
tests also pass under the race detector.

Not checked. No real VM: nothing here has KVM. How long a real VM's agent takes to connect after its host answers is
not known; two minutes is a guess.

Known and left.

- No web change: nothing in the browser sends `vm` yet. That is the next slice.
- **A real VM cannot clone yet, so this must not be offered in the web client as it stands.** The VM's agent clones
  with `gh`, run with a bare environment (`ExecGH` in `internal/terminalhost/repo_clone.go`), and first asks
  `gh auth status`. A VM's GitHub sign-in is a named value its host hands it in memory (`/run/reet/signins.json`),
  which nothing in the clone reads, so every clone in a VM answers `not_signed_in`, a public repository included.
  The job then destroys the VM and says "NAME has no GitHub sign-in to clone REPO with." The machine side is owed:
  give the guest's `gh` the handed sign-in for the clone, and let a public repository clone with none (the spec's
  part 2). MICRO-VM-7 noted the same gap for sessions.
- A real host makes one VM at a time and answers `busy` to a second request, so two starts at once give one VM and
  one refusal. The Factory will need to queue.
- A host that drops in the instant between the route's check and the request is told its VM "may still be there",
  though nothing was sent.
- A VM's projects deleted with it record no `project-remove` event: the events show `project-add` and `vm-destroy`.
- `reet_list_factory_projects` over MCP lists a VM's project with a machine id that its machine list does not hold.
- A machine id that is a VM is refused with the sentence about turning VMs on, which a VM cannot do.
- Revoking a VM's record by its id (the plain `revoke` action, from before this slice) leaves a running VM that
  nothing lists; `reet agent vm destroy NAME --confirm` on the host removes it.
- Not tested: the stages `vm` and `connect` as reported, a VM that cannot clone at all, a project that cannot be
  saved, and a VM whose record cannot be found after its host said it was made.
- The job lives in the controller's memory, as clone jobs do. A controller restarted mid-job leaves the VM running and
  listed under its host on Machines, where **Destroy…** removes it.
- The temporary-project clean-up skips a VM's project. Until VMs are ended by themselves, a VM and its project stay
  until the person destroys the VM on Machines.
- A destroyed VM's record is still removed, not kept marked as gone, so its sessions and transcripts go with it
  (`revokeSyncAgentTx`). This must change before sessions in VMs are offered in the web client.
- `machineNames` now accepts a VM wherever a project route takes a machine, so a project can be added by hand on a
  VM, and a VM's GitHub repositories can be listed.
- The account's limit of clones running at once counts clones into VMs; the host's own limit of VMs is the host's to
  refuse.
- What MICRO-VM-9 left still stands.

Next. The choice at start in the web client (part 2): **In a VM** or **On the machine** where the machine can, the
steps shown while the VM is made, and a session that says its host's name and "in a VM". Before that is offered, keep
a destroyed VM's record marked as gone.
