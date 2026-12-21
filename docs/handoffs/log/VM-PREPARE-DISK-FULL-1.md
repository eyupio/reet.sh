## VM-PREPARE-DISK-FULL-1: prepare stops when QEMU pauses the build VM for a disk error (21 December 2026)

Why. On PROD_Snicket (ns3142913, root filesystem 108 GB, 96% used, 5.1 GB free after the failure)
`reet agent vm prepare` with five agents printed "ran setup script 6 of 6" and nothing more for 30 minutes, then
"the guest was not done after 30m0s". The console ended after the four `systemctl enable` lines, so the guest had
stopped in its last steps (`: > /etc/machine-id`, `sync`). The VM's disk is a `-drive` with QEMU's default
`werror=enospc`: when the qcow2 cannot grow because the host's disk is full, QEMU pauses the guest (status `io-error`)
and nothing in the guest can say so.

- `internal/vmhost`: `powerDown`'s QMP exchange is now `qmp(socket, commands...)`, which returns the last answer;
  `qmpStatus` asks `query-status`. `Prepare` asks it about once a second while the build VM runs, and on `io-error`
  stops the VM and fails with "QEMU paused the build VM because it could not write the VM's disk. This machine's disk is
  most likely full: free some room for DIR, which has N GB free, then run reet agent vm prepare again". The template the
  machine had is untouched, and the build disk is removed as with any failed prepare.

Checked: `go vet` and `go test ./internal/vmhost`; `TestPrepareStopsWhenQEMUPausesTheBuildVM` waits out its whole
timeout without the change. darwin build of `internal/vmhost` and `internal/scan`.

**Not done:**
- No check of free space before the build: what a template needs depends on its agents, and a pause is now reported
  within seconds anyway.
- A running VM paused the same way is not reported: status and the Machines page still show it as running.
- Not run on a real machine: the guest's `io-error` comes from QEMU's documented default, not from a reproduction here.
