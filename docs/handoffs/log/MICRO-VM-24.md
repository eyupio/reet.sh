## MICRO-VM-24: Start by a VM's id (16 December 2026)

Why. MICRO-VM-6 left three places that look a machine up by id in the machines-only list, so a folder in a VM was
"not a machine of yours" there: a project run's precheck, Gaffer's start-session tool and the session backlog. No
plan file: the slice is one new listing and three callers.

What changed.

- `store.SyncAgentsToStartOnFor` lists the account's machines and the VMs that still exist (`gone_at=0`).
- `projectrun.precheck`, `gafferStartAgentSession` and the backlog's create and edit check read it. A run member,
  a Gaffer start or a backlog item that names a VM is then treated as one that names a machine; a destroyed VM is
  still unknown.

Rulings.

- Gaffer may name a VM by its id or its name. `reet_list_machines` still lists machines only, so Gaffer learns a
  VM's id from a project's record and not from the machine list. Cost if wrong: Gaffer cannot offer a VM it was
  not told about, which is what a throwaway VM should be.
- A kept VM (shut down) is found, and the start then answers that the machine is not ready. Starting it again from
  a start is the next slice.

Checked. `go test ./internal/projectrun ./internal/store` and the Gaffer start, backlog and new VM tests in
`internal/api`; `go vet` on the three packages. The three new tests were seen to fail first.

Not checked. The whole `internal/api` package and the rest of the suite are left to CI. Nothing ran on a real VM.

Left. The projects bar, desks, the Sessions screen and the start flows still read a project in a VM or a kept VM
as "machine not ready". Activity has no sentence for a VM kept or started again.

Review. One fresh reviewer read the branch: nothing critical, one important finding, fixed. The three tests'
"until it is destroyed" halves destroyed a VM with no session, whose record is deleted outright, so none of them
pinned the `gone_at=0` filter. `TestADestroyedVMIsNotListedToStartOn` in `internal/store` destroys a VM that has a
session, whose record is kept, and was seen to fail with the filter taken out.

Minor findings left as they are.

- Gaffer matches a machine by id or name in one pass, so a machine named as another record's id, or two names that
  differ only by a non-ASCII letter's case, can pick the wrong one. Both need the owner to have named them so.
- Gaffer's tool description and its not-found sentence point at `reet_list_machines`, which lists no VMs.
- A destroyed VM reads differently in each flow: the backlog's start names it as destroyed, Gaffer says no machine
  has that name, and a run says the machine is not enrolled.
- A kept VM asked for by Gaffer probably answers that the machine is reconnecting.
- A queued backlog item or a pending run does not hold a temporary project's VM against the sweep, as it does not
  hold a machine's temporary project.
- The fleet model list leaves VMs out.
