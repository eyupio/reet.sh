## MICRO-VM-SPIKE-5: a host-to-guest channel for task 5 of the micro VM spike (13 December 2026)

Why. Task 5 asks how an agent's sign-in reaches a VM. It was written for the first script, `run.sh`, which the real
machine could not use; `vm.py`, which replaced it, had no channel from the host, so a sign-in could only have gone
through the browser terminal or the controller, which the plan forbids.

What changed. Only the plan, `docs/superpowers/plans/2026-12-13-micro-vm-spike.md`:

- `vm.py` gives the guest one channel from the host (a socket, `NAME.chan`) and a `take FILE DEST` command that writes
  the file `feed.py` is sending, readable by its owner only. Its check run prints what came through.
- Task 5 is rewritten for `vm.py`: a new guest with the channel, the access token alone, a credential made for VMs,
  GitHub, and removing every copy. It also records when the copied access token runs out.

Checked. Without KVM, as root in a container with QEMU as `nobody`: the guest printed the content of a file the host
sent, with mode 600, and with nothing sent `take` failed and the guest printed `CHANNEL=nothing`. The first version of
`take` would have written an empty file there and called it done, which a review caught. The first-boot file of the
install form parses and holds `take`. The scripts taken out of the plan are byte for byte the ones that ran.

Not checked. Nothing with KVM, and nothing with a real sign-in: steps 2 to 4 of task 5 are the owner's to run, with
the sign-ins they choose. `take` from a reet terminal session rather than from first boot. Whether an agent accepts a
sign-in file with no renewal token is the question the task asks, not something known.
