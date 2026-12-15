## MICRO-VM-18: a microVM that ends by itself (15 December 2026)

Why. Every start in a reet microVM took one of its host's slots (two by default) and the microVM stayed until someone
destroyed it on Machines, so a third start was refused. The design's "Ending one"
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`) has the controller destroy a VM when its session is
finished and its clone holds nothing that is not on GitHub. The owner chose to build that before offering a microVM
for saved projects. The plan is `docs/superpowers/plans/2026-12-15-micro-vm-auto-end.md`.

What changed.

- The clean-up that removes a temporary project's clone (`sweepTemporaryProject` in
  `internal/api/folder_projects_temporary.go`) skipped a VM's project. It now makes the same checks for one: past its
  grace, nothing using the project, and the VM's own report that the clone can be removed (it fetches first where it
  can, so a merged pull request is seen). Where it would delete the clone it has the host destroy the VM instead, with
  the call the Machines page uses (`removeVM`), and records `vm-destroy` from `system`. The VM's project goes with
  its record, as it does when a person destroys one.
- A VM is left alone while a session is open anywhere on it or another project is on it (`vmInUse`). That is looked
  at again immediately before the host is asked.
- A VM whose clone holds work stays, running, and its project says why ("The clone on NAME.HOST is kept: …"). A host
  that will not destroy it now (locked, busy, offline, silent) leaves the VM and its record, and the project says
  "reet could not destroy NAME by itself: … If NAME is still listed on Machines, you can destroy it there." The next
  look, five minutes later, tries again while the VM's own agent is still connected.
- A project the person kept is not temporary, so its VM is never destroyed for them.
- The two lines under the choice say so. Start an agent: "Once its sessions are done reet destroys the microVM,
  unless its clone holds work that isn't on GitHub." The launch bar's repository dialog, where the microVM is made
  before any session: "reet destroys the microVM once nothing uses it and everything in its clone is on GitHub.", in
  place of "The microVM stays on HOST until you destroy it on Machines."

Checked. `internal/api/vm_projects_test.go`: a VM destroyed once its project is done with (the VM asked about its
clone, the host asked to end it by its own name, no clone deleted inside it, project and record gone, the event);
one kept for unpushed work; one left alone while new, with a session elsewhere on it, or with another project on it;
a host that is busy, then free; a kept project. The first, second and fourth were seen to fail first; the others
guard the new code. `go vet ./...`, `go test ./internal/api ./internal/store`. In the web client the two sentences
were changed in `vm-start` and `add-project-github` first and seen to fail; `npm run check`, and `start-agent` and
`desks` as well.

After review. One reviewer read the branch and found nothing critical. Fixed, each with a test seen to fail first
unless said:

- What uses a VM was read from the account's own list of sessions, which leaves out a viewer's sessions, archived
  ones and all past the first hundred, so a VM could be destroyed under a running session. `vmInUse` now asks for
  the live sessions on the VM itself (`LiveTerminalSessionIDsOn`).
- The fence was looked at once per sweep, and a sweep can run for minutes. It is looked at again with what uses the
  VM, immediately before the host is asked.
- A host's refusal was written onto the project as the sentence made for the Destroy button ("… Try again."), with
  nothing to press. It now says what reet tried and where the person can do it.
- The sentences under the choice promised "unless that would lose work" and, on the launch bar, "once its sessions
  are done". Only the clone is looked at, and the launch bar's microVM may never have a session. They now say that.
- Two cases had no test: a session started while the VM was being asked about its clone, and a VM that had a
  session (which keeps its record, marked gone, so the session can still be read). Both passed when written; the
  first was seen to fail with the second look removed.

Not checked. Nothing ran against a real VM: the host and the VM in these tests are the suite's fake machine.

Left.

- The second half of "Ending one": a VM that holds work is not shut down with its disk kept, and Machines does not
  show it as kept with its reason and size or offer **Start it again**. It stays running, holding its slot, until
  its work is pushed or a person destroys it. Its reason is on its project, not on Machines.
- The reason names the VM by its record name ("vm-a41f.studio"), as the Machines page does.
- A session started on the VM between the last look and the host's answer (up to about two minutes when the host is
  slow) goes with the VM.
- Only the clone is looked at. Anything else on the VM's disk (a second repository cloned beside it, files in the
  home folder, ignored files) goes with it unseen. The design makes the clone the test.
- A host that never answers may have destroyed the VM all the same. Its record then stays on Machines and its project
  stays with the sentence above until the person destroys it there; reet does not ask again once the VM's own agent
  is gone, because it could not tell whether work had been added.
- A VM that stays because another project is on it says nothing about why. The `vm-destroy` event has no sentence
  of its own in Activity. The same list of sessions is still what a clone on a machine is checked against.
- A microVM made from the launch bar and never started on is destroyed like any other once its grace (30 minutes) is
  over and nothing uses it.
- Saved projects with a GitHub remote, "VM only" machines and the Factory are still to do.
