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
  that; the next look, five minutes later, tries again.
- A project the person kept is not temporary, so its VM is never destroyed for them.
- The two lines under the choice say so: "Once its sessions are done reet destroys the microVM, unless that would
  lose work." (Start an agent and the launch bar's repository dialog, where it replaces "The microVM stays on HOST
  until you destroy it on Machines.").

Checked. `internal/api/vm_projects_test.go`: a VM destroyed once its project is done with (the VM asked about its
clone, the host asked to end it by its own name, no clone deleted inside it, project and record gone, the event);
one kept for unpushed work; one left alone while new, with a session elsewhere on it, or with another project on it;
a host that is busy, then free; a kept project. The first, second and fourth were seen to fail first; the others
guard the new code. `go vet ./...`, `go test ./internal/api ./internal/store`. In the web client the two sentences
were changed in `vm-start` and `add-project-github` first and seen to fail; `npm run check`, and `start-agent` and
`desks` as well.

Not checked. Nothing ran against a real VM: the host and the VM in these tests are the suite's fake machine.

Left.

- The second half of "Ending one": a VM that holds work is not shut down with its disk kept, and Machines does not
  show it as kept with its reason and size or offer **Start it again**. It stays running, holding its slot, until
  its work is pushed or a person destroys it. Its reason is on its project, not on Machines.
- The reason names the VM by its record name ("vm-a41f.studio"), as the Machines page does.
- A session started on the VM in the moment between the last look and the host's answer goes with the VM.
- A microVM made from the launch bar and never started on is destroyed like any other once its grace (30 minutes) is
  over and nothing uses it.
- Saved projects with a GitHub remote, "VM only" machines and the Factory are still to do.
