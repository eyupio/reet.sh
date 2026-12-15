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
- The record goes when the last of its sessions is archived (`dropGoneVMTx`, at the end of `archiveTerminalTx`), and
  with its host when the host is removed. A renamed host's gone VMs follow the new name as its other VMs do.
- A new VM may take a destroyed VM's name. The gone record then gives the name up and is called `NAME~<the first six
  of its id>.HOST`; `~` is in no VM's name.
- Starting a session on a destroyed VM, or reconnecting a chat of one, answers 409 `vm_destroyed`: "NAME was
  destroyed, so nothing can start on it. What its sessions said is still here to read." (`goneVM` in
  `internal/api/sync_control.go`). Archiving one of its sessions that had a worktree no longer waits for the machine:
  the worktree went with the disk.

Checked. Tests written first and seen to fail, in `internal/store/store_vm_gone_test.go` and
`internal/api/vm_gone_test.go`: sessions and transcript kept and the session ended; the old secret refused by the
sync routes, the private connection and the proof route; a VM with nothing to read removed; a machine never marked;
the place and the name freed, twice over; the record gone with its last archived session; a host's removal taking
gone records and transcripts; a host's rename; destroy over HTTP keeping the transcript and emptying `vms`; a start
and a reconnect refused, and an offline machine not told it was destroyed; a session with a worktree archived. Seven
of the new lines were each broken in turn and a test failed each time. `go test ./internal/store/ ./internal/api/`,
`go vet ./...`, `gofmt` and a darwin build pass.

Not checked. Nothing here ran against a real VM. The web was not changed or opened.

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
