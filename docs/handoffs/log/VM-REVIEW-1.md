## VM-REVIEW-1: every finding of a full review of the microVMs (21 December 2026)

**Why:** a review of the whole microVM feature, from the commands to the pages, compared with how others build the same
thing, found about seventy places where a VM could lose work, a sign-in could stop working, a host could fill up, or a page said
something untrue. This is the fix for them.

- **Sign-ins** (`internal/claudesignin`, `internal/scan`): a renewal is finished and saved, with an fsync, whatever
  happens to the request that asked for it; a refused sign-in is told from a network that is down; a guest is handed what
  `status` says it is; `git`'s name and email go in; each setting says when it applies.
- **The fence** (`internal/vmegress`): a running VM follows a key set again on the machine; a request is sent again on a
  connection the server had retired; addresses are tried with a short stagger; paths are compared by segment; refusals
  are JSON where a client expects it; a key a service refused is logged and shown.
- **The host** (`internal/vmhost`): `vm.json` is written before the disk and fsynced, and an unreadable one stops every
  clean-up; the work disk is cleared at each boot, so old work never lands twice; work outside the checked-out branch
  stops a bring and is named; Git LFS files travel; memory, disk and CPU are checked; `discard` gives space back; the
  console log is bounded; a start watches QMP in place of a fixed three seconds.
- **The controller** (`internal/api`): a session is reserved under the same gate that a removal takes; a host's removal
  names the copied work it would lose; `vm_making` records a VM before it is asked for, and the sweep ends one whose
  start never finished; a busy host is asked again for three minutes; machines are swept side by side, eight at a time;
  `terminalbroker.Unheard` is the one test for "asked, and not heard from".
- **The pages**: Home starts a kept VM, Machines offers a start for one that is down, and each removal says what it loses.

Both reviews were then repeated on the result, and what they found is fixed too:

- **Work:** every version of an LFS file in the commits comes back; a plain folder's patch holds contents, not pointers;
  what lands is synced before the VM's disk goes; an unchanged submodule and an older stash no longer block a bring.
- **Sign-ins:** a key set again for another host stays out of running VMs; a renewal the disk had no room for is kept in
  memory and saved later; requests do not queue behind another process's renewal; a VM's proxy has 50 seconds to finish
  one; the renewal token follows no redirect.
- **The fence:** each stream has its own 256 KiB upload window; paths may hold spaces and letters of any script;
  LFS and release hosts are in the base list, which is copied only to a machine with no list of its own.
- **The controller:** a VM that worked on after its work landed is never destroyed by trying again (its item keeps the
  branch and says why the rest did not come back); no session starts on a VM while it is ended, whoever ends it, and one
  may start while the sweep only looks; a VM someone used is not swept as unfinished, nor after a restore; a kept VM's
  start waits for a busy host too.
- **The template:** a timer sets the guest's clock by its hardware clock, and a checkout whose LFS files cannot be
  fetched keeps the pointers in place of failing.

**Checked:** `go vet` for Linux and macOS; the Go suite; the web unit tests and `svelte-check`; the VM, machines, launch,
projects and phone browser suites. Real Ubuntu guests were booted, stopped, started again and made into a template under
QEMU's emulation (`TestDevice…` with `REET_VM_DEVICE_ACCEL=tcg`), where the timer also set a clock put back to 1970 right.

**Not done:**

- No run on a real KVM host, and none of a copy and its bring in a real guest. The changes inside the guest (the
  LFS filter, the shorter stop of the user's own service manager, `take-signins` failing a start) need
  `reet agent vm prepare` before a machine has them.
- git's two RPCs are refused with a plain line and not in git's own packet form, and the proxy does not go through a
  machine's own `HTTPS_PROXY`: nobody has asked for either.
- QEMU's `-sandbox` needs a KVM host to try on.
- A kept VM is given 60 seconds to stop, as before, where a bring has 150: its disk stays, and it writes its work again
  at the next stop.
