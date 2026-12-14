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
  the account's own 20, and at most 64 VMs enrolled or waiting (`store.MaxVMsPerHost`); the route shares the
  enrolment limiter (30 an hour, here for each host) and refuses a read-only account's machine as the other machine
  routes do.
- The VM spends the code where every machine enrols. Its record is named `<name>.<its host's name>` whatever the
  guest sends, has its host's skill mode as it is at that moment, has automatic updates off, and never replaces a
  machine: a name an enrolled machine has, or that is another name for one, is refused when the code is asked for
  and again when it is spent.
- A VM's credential opens six of the machine routes and no other (`vmRoutes` in `internal/api/enrol.go`): identity,
  poll, result, the private connection's address, its skills report and a private skill's files. Everything else a
  machine's credential opens answers 403, `A VM's enrolment does not open this.`: importing skills into the
  library, the inventory scan, content observations, Core additions, update stages, and asking for a child code.
  On the private listener a VM may connect, be controlled and carry terminals; it is not served the software archive.
- Removing a host (revoking its enrolment or forgetting the machine) removes its VMs' records, cuts their
  connections and deletes its unspent child codes. Turning automatic updates on for a VM, and **Update now** for
  one, are refused.
- `reet agent enroll --again` on a host drops the child codes its old secret asked for. Its VMs stay.

Decided on the way, and open to being changed.

- Only a machine enrolled with a code or from a signed-in browser, on a controller with accounts, may have VMs. A
  machine enrolled with a personal token keeps needing that token, and a controller without accounts cannot tell one
  machine from another, so neither has a credential of its own to stand behind a VM. This rules out the simplest
  self-hosted install (no accounts) until someone decides how a VM's narrower credential would work there.
- A VM's name is the controller's, `<name>.<host>`, so a guest cannot choose it. The name is one string in the
  machine list for now; folding VMs under their host is the listings slice.
- A VM takes its host's skill mode once. A mode changed on the host later reaches only VMs made after.
- `--again` on a host keeps its VMs, because removing them deletes their sessions. A VM made with a stolen host
  secret therefore outlives the rotation until the person removes it under Machines.
- Core additions are refused for a VM: they are asked for machine by machine, and a VM is not a machine the person
  manages. The skills its host's mode gives it come by the poll and the skill's files, which are open.

Checked. Store tests: two guests racing for one child code enrol one; the record's name, host, skill mode and
updates; who may have a child code (not an unknown machine, another account's, one enrolled with a token or without
accounts, nor a VM) and which names; the cap for each host apart from the account's; a taken name at both moments;
removal of a host's VMs and codes; updates refused. Controller tests: the route end to end and its events (none
holds a code or a secret); every other kind of credential refused; every machine route decided for a VM (the test
fails when a machine route is in neither list) and asked with a VM's and its host's credential; the software
archive; both ways of removing a host, and a VM's live connection closing with each. Switching the gate off makes
the route test fail, as it should. One fresh review of the whole branch, told to attack as a holder of a VM's id and
secret: it found no request that reaches outside the six public routes and three private ones (path tricks
included), and no critical finding. Six things were fixed from it, each with a test seen to fail: the route lacked
the read-only check; child codes outlived `--again`; nothing bounded a host's VMs; a child code could take another
name of a machine; **Update now** gave a VM an update job; nothing tested the live connections.

Not checked. No real VM enrolled: nothing asks for a code yet. A VM over the private listener (hello, control,
terminal data) was not exercised beyond its credential being read; nothing there treats a VM differently.

Known and left.

- A VM is still listed as a machine everywhere a machine is. The listings slice must land before the machine side
  lets a VM exist, and must shut these for a VM: setup copies and saved setups with a VM as the source; **Keep** of
  a skill a VM reports as new; software batches; Core additions (a VM's poll still advertises them); skill mode
  changes on a VM, and a host's change reaching its VMs (a host set to Scan only should leave its VMs none); merging
  a VM with a machine. It must also leave VMs out of offline and disk notices, plan meters, the fence's list and
  the count that waits on machines for a deleted skill.
- An older controller opened on a database that holds VMs would read each as a full machine, and an unspent child
  code as a person's. The owner chose to block that only where VMs exist: `store.SchemaVersion` is now 5, a database
  is stamped 4 (`schemaWithoutVMs`) until the first child code is stored, and `CreateVMEnrolCode` raises it to 5 in
  the same transaction (`markVMSchemaTx`, `TestADatabaseIsMarkedNewerOnceAHostAsksToEnrolAVM`). An older reet then
  refuses the database and any copy of it; a controller that never has VMs goes back as before. The mark is never
  lowered, also not when the last VM is removed. The next change that needs a new schema for every database must
  take 6 and keep this rule. No changelog fragment yet: nothing asks for a child code until the machine side lands,
  and that change should say it.
- The private listener has no list: each of its four routes checks the machine for itself, and only the software
  archive refuses a VM. A fifth route added there is open to a VM unless it refuses.
- A VM's skills report writes text the person reads in skill activity.
- A renamed host's VMs keep the old suffix. A controller moved from accounts to no accounts with VMs in it treats
  them as it treats every machine there.
- A VM's capabilities are stored as it sends them, a report of hosting VMs included; the child code route is what
  stops nesting.
- The automatic review of the pull request found that a VM enrolled between a removal's reading of the host's VMs
  and the removal itself kept its live connection. `RevokeSyncAgent` and `ForgetMachineFor` now return the ids they
  deleted and both handlers cut those (`TestRemovingAHostNamesEveryRecordItRemoved`). Forgetting a machine still
  reads its VMs first, only to ask their sessions to end; a VM enrolled in that moment has none worth asking.
- Destroying a VM and keeping its record as gone is the "ending one" slice; today removing a VM's record deletes
  its sessions as removing any machine does.

Next. The listings (VMs folded under their host and left out elsewhere), then the machine side: the host asks for
the code when it starts a VM and hands it over the VM's own channel, and the guest enrols at first boot.
