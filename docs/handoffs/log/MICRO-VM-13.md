## MICRO-VM-13: a destroyed VM keeps what its sessions said (15 December 2026)

Why. The thirteenth slice of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Ending one").
Destroying a VM removed its record as removing a machine does (MICRO-VM-9), and a machine's sessions and their chat
transcripts go with its record. The design keeps a destroyed VM's record, marked gone, so that history stays
readable, and the choice at start cannot be built on a destroy that loses it. The plan is
`docs/superpowers/plans/2026-12-15-micro-vm-gone-record.md`.

What changed.

- A machine's record has `gone_at` (`sync_agents`, `SyncAgent.GoneAt`). `MarkVMGone`
  (`internal/store/store_sync_control.go`) is what the controller does once a host says a VM is destroyed. A VM with
  a session that is not archived keeps its record: it loses its secret, its queued work, its desk panes, its projects
  (folders on the disk that went) and what it last reported, and its sessions that were starting, running or ending
  become ended. A VM with no such session is removed as before. Only a VM can be marked.
- A gone record is not a VM anywhere VMs are listed or counted: `VMsOf`, the Machines page's `vms`, the cap on a
  host's VMs, and Destroy itself (asked twice, the second answers "Only a VM can be destroyed from here." and the
  host is not asked). It cannot sign in on any route: its secret's hash is cleared and `AgentSecretHash` answers not
  found. `SyncAgentsWithVMsFor` still returns it, as that is how a session's machine is named.
- The record goes when the last of its sessions is archived or removed from history (`dropGoneVMTx`, at the end of
  `archiveTerminalTx` and `archiveTerminalOnClose`), and with its host when the host is removed. A renamed host's
  gone VMs follow the new name as its other VMs do.
- A new VM, or a machine, may take a destroyed VM's name. The gone record then gives the name up and is called
  `NAME~<the first six of its id>.HOST`; `~` is in no VM's name. A machine that enrols naming a gone record as the
  one it replaces does not replace it.
- A gone record does nothing as a machine: `lockRemoteAgent` refuses it for everything a machine does, so a
  connection that proved who it was just before the destroy cannot finish its hello after it. The person can still
  end, archive and remove its sessions.
- An end a session had been asked for and the VM never answered is finished by the destroy, and a session that was
  to leave history leaves it.
- Starting a session on a destroyed VM, or reconnecting a chat of one, answers 409 `vm_destroyed`: "NAME was
  destroyed, so nothing can start on it. What its sessions said is still here to read." (`goneVM` in
  `internal/api/sync_control.go`). Archiving one of its sessions that had a worktree no longer waits for the machine:
  the worktree went with the disk.

Checked. Tests written first and seen to fail, in `internal/store/store_vm_gone_test.go` and
`internal/api/vm_gone_test.go`: sessions and transcript kept and the session ended; the old secret refused by the
store functions the sync routes, the private connection and the proof route sign a machine in with (not over HTTP);
a hello from a gone record refused; a session removed from history taking the record; ends asked before the destroy
finished by it; a machine not replacing a gone record; a VM with nothing to read removed; a machine never marked;
the place and the name freed, twice over; the record gone with its last archived session; a host's removal taking
gone records and transcripts; a host's rename; destroy over HTTP keeping the transcript and emptying `vms`; a start
and a reconnect refused, and an offline machine not told it was destroyed; a session with a worktree archived. Seven
of the new lines were each broken in turn and a test failed each time. `go test ./internal/store/ ./internal/api/`,
`go vet ./...`, `gofmt` and a darwin build pass.

One older test was made steady on the way. `TestTemporaryProjectWaitsWhileNewOrInUse` ("a Factory outcome still
running on it") failed once in a whole run of `internal/api` here, and 5 times in 240 when run alone under load: the
server's own outcome pass, when slow to start, settled the test's outcome that has nothing to start, so the project
was no longer in use. The subtest now stops that pass first; 0 in 240 under the same load. Nothing in this slice
touches outcomes.

Not checked. Nothing here ran against a real VM. The web was not changed or opened. The refused hello is tested at
the store, not over a held websocket; both connection routes close on that refusal. No test covers the cancelled
queued work or the cleared desk panes.

Left.

- The web does not say that a session's VM was destroyed: such a session reads as any ended session, under the name
  the web has for a VM today. The choice at start is where a session comes to say its host and "in a VM".
- **Continue** on a destroyed VM's chat is refused. The design has it start a new VM on the branch the work was
  pushed to.
- A destroyed VM's chat has no closing line of its own in the transcript; the session's state says it ended.
- A gone record goes with its last archived session even when an archived Factory outcome names that session.
  Factory work does not run in VMs yet; part 3 decides whether an outcome holds the record.
- Removing a machine by hand (`revoke` on a gone record's id) still deletes it and its history. Nothing in the web
  offers that for a gone record.
- A start from a desk, the Factory or a project run on a destroyed VM says the machine is offline, not that it was
  destroyed. The broker's `CreateSessionReserved` is where that sentence belongs.
- A gone record gives up its name when a code for a VM of that name is made, even if the code is never spent.
- A session of a gone VM that had a worktree is not removed from history by "end and remove": archive it instead.
- `reet agent enroll --again` on a machine has the same window a hello had: a machine removed between its proof and
  its new secret. That is older than VMs and is not changed here.
