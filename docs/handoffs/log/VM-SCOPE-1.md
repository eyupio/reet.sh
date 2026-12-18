## VM-SCOPE-1: a VM's programs run in a systemd scope of their own (18 December 2026)

Why. VMs were started with only `Setsid`, which leaves them in the agent's control group. Under a systemd unit with
the default `KillMode=control-group`, `systemctl restart reet-agent` (and so every update) killed QEMU, passt and a
fenced VM's proxy along with the agent, although the code meant them to outlive it.

What changed.

- `internal/vmhost/host_linux.go`: `systemdScope` probes once (`/run/systemd/system`, `systemd-run` on the path, a
  trial `systemd-run --scope --quiet --collect [--user] true`) and gives that prefix, or nothing. `boot`'s `start`
  runs QEMU, passt and the egress process through it. `systemd-run --scope` execs the program after moving itself into
  the scope and closes no files (checked in systemd v255 and main), so the recorded PIDs and file 3 are unchanged.
  `--user` for a non-root agent, the system manager for root. A program not on the path is still refused before the
  scope starts.
- `Host.scope` (unset in tests that build a Host by hand) is set to `systemdScope` by `New`; non-Linux returns nil.
- `docs/reet-microvms.md` says when VMs outlive an agent restart.

Tests. `TestEveryProgramOfAVMRunsInAScopeOfItsOwn` starts an unfenced and a fenced VM through a stand-in wrapper and
checks each program went through it, the recorded PIDs are the programs' own and the proxy still got its config.

Not checked. No systemd in the cloud container: the real `systemd-run` path is unproven until check 3 of
`scripts/vm-fence-checks.sh` runs on a KVM machine (restart the agent, the VM keeps running). A non-root agent in a
system unit has no user manager and gets no scope (marked `shortcut:`).
