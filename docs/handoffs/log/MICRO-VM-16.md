## MICRO-VM-16: the VM choice on Home's launch bar (15 December 2026)

Why. Part 2 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` gives the choice to "Start an agent
and Home's launch bar". MICRO-VM-15 did Start an agent. The launch bar still cloned onto the machine only, and it did
not know a VM at all: a project that Start an agent had cloned into a VM read "Choose an enrolled machine." there and
could not be started. The plan is `docs/superpowers/plans/2026-12-15-micro-vm-launch-bar.md`.

What changed. The web client only.

- The launch bar's "A repository from GitHub" dialog (`web/src/lib/launch/LaunchRepoDialog.svelte`) shows "Runs: In a
  VM / On the machine" under the machine, from the same `vmChoice` as Start an agent, with In a VM chosen. In a VM it
  clones with `cloneForStart({ vm })`, says each step the controller reports, and never uses a project already on
  the machine. A machine that cannot run VMs yet says why in place of the choice.
- Nothing starts from that dialog, so a VM whose skills had not arrived does not stop anything: the bar names the
  project and its status line says "The VM is ready, but its skills had not arrived. Start to carry on without them."
- Home hands the launch bar its machines and every VM a project is on (`launchMachines`, from `sessionMachines`), so
  a project on a VM is named "HOST · in a VM" and starts there. When a project arrives on a machine Home does not
  know, Home reads the fleet again.
- No picker lists a VM: the bar's machine slot, its Home folder options and the dialog's Machine picker leave out
  anything with a host of its own.
- `readiness` says "This VM was destroyed." for a destroyed VM's record, where it said the machine was reconnecting.

Checked. New cases in `web/tests/add-project-github.e2e.mjs`, beside the launch bar's existing repository case and on
its fixtures: at 1440 px light and 390 px dark with touch, the choice with In a VM chosen, its line, the choices at
least 44 px tall under a finger, no sideways scroll, the steps shown, `vm: true` sent, the bar naming the project
at "studio · in a VM" and the session created on the VM's id; and once each, On the machine (no `vm` sent), a
machine that cannot run VMs yet, a machine that says nothing about VMs, a VM without its skills, a saved project on a
VM and one on a destroyed VM with no VM in any picker, and a fleet that cannot be read after the VM is made (Start
stays off, one clone request). The In a VM case and the saved-project case were seen to fail first. `npm run check`
passes, and so do `vm-start`, `vm-session`, `launch`, `launch-options`, `home`, `session-board`, `sessions` and
`start-agent`.

Not checked. Nothing here ran against a real VM: every answer in the suite is synthetic.

Left.

- The plan had a suite of its own (`vm-launch`); the cases went into the suite that already has the launch bar's
  repository dialog and its fixtures.
- If the fleet cannot be read after the VM is made, the bar names the project and Start stays off with "Choose an
  enrolled machine." until Home next reads its machines. The sentence does not say the VM exists.
- Only Home's launch bar knows VMs. Start an agent, the projects bar, desks and the Sessions screen still read a
  project on a VM as one whose machine is not ready.
- A project with a GitHub remote is still not offered a VM, and there are no "VM only" machines.
- A VM made from the launch bar is kept until the person destroys it on Machines, as one made from Start an agent is.
- Closing the dialog while a VM is being made does not stop it: the VM and its project still appear.
