## MICRO-VM-5: a host can ask for a code that enrols a VM as its child, with a narrower credential (14 December 2026)

Why. The fifth slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Enrolling it"),
the controller's half. No machine asks yet, so no VM can exist and nothing a person sees changes. The plan is
`docs/superpowers/plans/2026-12-14-micro-vm-child-enrolment.md`.

What changed.

- A machine record can have a host: `sync_agents.parent_id`, `SyncAgent.ParentID` (`parentId` in JSON). A record
  with one is a VM. `VMsOf` lists a host's.
- `POST /api/v2/sync/vm-enrolments`, body `{"name":"vm-a41f"}`, answers a machine's own id and secret, alone, with
  `{"code","expiresAt","host"}`: a single-use enrolment code, good for 15 minutes, that also holds the host's id and
  the VM's name (`enrol_codes.parent_agent_id`, `vm_name`). A host holds at most 8 unspent ones, counted apart from
  the account's own 20, and the route shares the enrolment limiter (30 an hour, here for each host).
- The VM spends the code where every machine enrols. Its record is named `<name>.<its host's name>` whatever the
  guest sends, has its host's skill mode as it is at that moment, has automatic updates off, and never replaces a
  machine: a taken name is refused when the code is asked for and again when it is spent.
- A VM's credential opens six of the machine routes and no other (`vmRoutes` in `internal/api/enrol.go`): identity,
  poll, result, the private connection's address, its skills report and a private skill's files. Everything else a
  machine's credential opens answers 403, `A VM's enrolment does not open this.`: importing skills into the
  library, the inventory scan, content observations, Core additions, update stages, and asking for a child code.
  On the private listener a VM may connect, be controlled and carry terminals; it is not served the software archive.
- Removing a host (revoking its enrolment or forgetting the machine) removes its VMs' records, cuts their
  connections and deletes its unspent child codes. Turning automatic updates on for a VM is refused.

Decided on the way, and open to being changed.

- Only a machine enrolled with a code or from a signed-in browser, on a controller with accounts, may have VMs. A
  machine enrolled with a personal token keeps needing that token, and a controller without accounts cannot tell one
  machine from another, so neither has a credential of its own to stand behind a VM. This rules out the simplest
  self-hosted install (no accounts) until someone decides how a VM's narrower credential would work there.
- A VM's name is the controller's, `<name>.<host>`, so a guest cannot choose it. The name is one string in the
  machine list for now; folding VMs under their host is the listings slice.
- A VM takes its host's skill mode once. A mode changed on the host later reaches only VMs made after.
- Core additions are refused for a VM: they are asked for machine by machine, and a VM is not a machine the person
  manages. The skills its host's mode gives it come by the poll and the skill's files, which are open.

Checked. Store tests: two guests racing for one child code enrol one; the record's name, host, skill mode and
updates; who may have a child code (not an unknown machine, another account's, one enrolled with a token or without
accounts, nor a VM) and which names; the cap for each host apart from the account's; a taken name at both moments;
removal of a host's VMs and codes; updates refused. Controller tests: the route end to end and its events (none
holds a code or a secret); every other kind of credential refused; every machine route decided for a VM (the test
fails when a machine route is in neither list) and asked with a VM's and its host's credential; the software
archive; both ways of removing a host. Switching the gate off makes the route test fail, as it should.

Not checked. No real VM enrolled: nothing asks for a code yet. A VM over the private listener (hello, control,
terminal data) was not exercised beyond its credential being read; nothing there treats a VM differently.

Known and left.

- A VM is still listed as a machine everywhere a machine is, and the browser's actions on a machine (update now,
  setup copies, software batches, Core additions, disk review) are not refused for one. That is the listings slice,
  and it must land before the machine side lets a VM exist.
- An older controller opened on a database that holds VMs would read each as a full machine. Nothing stops that
  today (the schema version is not raised, as for any added column). Decide before a VM can exist: raise it, or
  have a rollback remove VMs first.
- A VM's capabilities are stored as it sends them, a report of hosting VMs included; the child code route is what
  stops nesting.
- A VM's name is checked against enrolled machines, not against other names of a machine (aliases).
- Destroying a VM and keeping its record as gone is the "ending one" slice; today removing a VM's record deletes
  its sessions as removing any machine does.

Next. The listings (VMs folded under their host and left out elsewhere), then the machine side: the host asks for
the code when it starts a VM and hands it over the VM's own channel, and the guest enrols at first boot.
