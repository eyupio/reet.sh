## MICRO-VM-SPIKE-3: reet enrols in a guest, once two things in the first boot are put right (13 December 2026)

Why. Task 4 of the micro VM spike asks whether reet's machine agent runs in a guest, enrols and opens a session. The
person ran it on a real machine with KVM, as root, with QEMU giving up root.

What was found, in two runs.

- The first run's install ended with `exit=2`. `scripts/install.sh` on `main` installs the latest release, v1.0.0,
  and then calls `reet configure`, which that release does not have. Reproduced outside a guest. The plan's `vm.py`
  now asks for the `dev` build, which is what the controller ran.
- The second run enrolled: the controller listed the guest as a machine added by code, on the controller's own build,
  in Scan only, and it kept polling. It had no control connection and no terminal access. The guest's log says why:
  the service install failed and the agent was started in the background. At first boot nobody has logged in as the
  guest's user, so it has no user service manager, and the background agent does skill sync only. `vm.py` now turns
  lingering on for that user and waits for its service manager before the install.
- In both runs QEMU and passt ran as `nobody` with no capabilities, and the guest was up with its packages installed
  about 25 seconds after start; the install itself took about 5 seconds more.

What changed. The plan only: `vm.py` in `docs/superpowers/plans/2026-12-13-micro-vm-spike.md` and the text of task
4's first step. The enrolled machine is now named `vm-spike-NAME`, so a second run does not meet the first one's
record.

Not checked. The corrected first boot has not run to an enrolled guest yet: without KVM it was shown only that the
guest's user can reach its service manager from the first-boot step. A session on the guest, an agent in it, and task
5 are still to do.

Next. Run task 4 again with the corrected `vm.py`, then record the result in `docs/research/micro-vm-spike.md` and
carry what it shows into the design: a template's first boot must give its user a service manager, or reet in a VM
must not depend on one; the release the install takes must match the host's build; and a guest is given the host's own
address, so it cannot reach a controller served straight from its own host.
