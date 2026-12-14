## MICRO-VM-2: a machine makes its own template with `reet agent vm prepare` (14 December 2026)

Why. MICRO-VM-1 could start a VM, and its owner had to put a stock image at `template.qcow2` by hand: a VM with no
reet in it and no agent. This is the second slice of the design's part 1
(`docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, "The template"), still with no controller change.
The plan is `docs/superpowers/plans/2026-12-14-micro-vm-template-prepare.md`.

What changed.

- `reet agent vm prepare [--agent claude] [--setup FILE] [--image FILE]`. It fetches the pinned stock image (Ubuntu
  24.04 minimal, build 20261211) into `~/.reet/vms`, keeps it only when its size and SHA-256 are the ones in reet's own
  code, copies it, grows the copy to the machine's disk limit and boots it once as a build VM. The guest installs the
  host's own reet binary, `tmux`, `git`, `gh`, `curl` and `ca-certificates`, gives its user a service manager that
  outlasts a login, runs the setup scripts as that user, and powers off. The disk then becomes the template.
- The guest is told what to do by a small disc reet writes itself (`internal/vmhost/seed.go`: plain ISO 9660 labelled
  `CIDATA`), so nothing new is needed on the host. The disc holds the instructions, the reet binary and the setup
  scripts, and no secret.
- `--agent claude` runs Claude Code's own installer in the guest, fetched to a file and then run, and links it into
  `/usr/local/bin`. Any other agent is the owner's script, `--setup FILE` (1 MiB at most). reet holds no other agent's
  install command.
- The guest says what it has done on its console in lines reet shows the owner. A step that fails stops the rest, and
  the command says which step and where the console is kept (`~/.reet/vms/.prepare/console.log`). Ctrl-C, a closed
  terminal and a 30-minute limit end the build VM. Until the guest says it is done and has powered off, the template
  the machine has is untouched.
- `template.qcow2` is now a link to a dated file. A VM records the file it was made from, so a VM made earlier, running
  or stopped, keeps its base when the template is replaced; a base goes when no VM uses it. A template that was put
  there by hand is replaced only when no VM was made from it, and the command names the VMs to destroy first.
- A VM grows its root to its own disk when it starts (`reet-grow.service` in the template), so a larger disk limit
  set after the template was made is used. A limit lowered below the template's own disk refuses a new VM, with the
  limit to set, where `qemu-img` would have made the smaller disk without a word.
- `reet agent vm status` says when the template was made. `reet agent lock --end-sessions` also ends a build VM.

Decided on the way, and open to being changed.

- `prepare` does not need VMs to be on: making a template starts nothing the controller could reach. It is refused on
  a locked machine and while the check reports anything but the missing template.
- `--image FILE` uses an image of the owner's as it is. reet checks only the image it fetches itself.
- The fetched image is kept beside the VMs (about 245 MB), so the next prepare downloads nothing.
- A prepare that fails keeps the console and nothing else: not the half-made disk.
- The build VM is not listed by `status` and not counted against the limit on VMs.
- "made" in `status` is the template file's own time, so for a template put there by hand it is that file's.

Found by a review of the whole branch, and fixed with a test each.

- A template put there by hand as a link, not a file, was replaced under the VMs made from it, whose disks name the
  template's own path. The refusal now covers both.
- That refusal came only after the download and the whole build, and left the build's files behind. It is now made
  before anything starts, and a template that cannot be put in place at the end is a failed prepare like any other.
- No test failed when a failed or cut-short prepare left its build VM running. The tests now read the stand-ins' own
  PIDs, and fail with the clean-up taken out.
- A disk limit lowered after the template was made gave new VMs a disk smaller than the template's filesystem.
- Clearing earlier templates removed any `template-*.qcow2`, so a file of the owner's named that way would have gone.
  Only names reet gives are removed now.
- From the automatic review of the pull request: a machine locked with `--end-sessions` while a prepare was still
  fetching or copying found no build VM to end, and the prepare then booted one on the locked machine. The lock is
  now read again when the build VM is about to boot, with the machine's VMs held as a start holds them.

Checked. Unit tests with stand-in programs, with the race detector: the disc read back by a reader written for the
test and by `isoinfo`; a download with the wrong content and a server error, each leaving nothing; the arguments
`qemu-img` and QEMU get; a guest that fails a step, one that powers off without saying it is done, a cancelled
prepare and one past its time, each leaving the old template, nothing running and nothing but the console; a second
prepare while one runs; what an earlier run left; a new template with a running and a stopped VM; a hand-placed
template in use, file or link; each refusal of the command, with nothing fetched. `go vet ./...`; `gofmt`; the
packages build for macOS.

A real guest, once, without KVM (`TestDeviceATemplateIsPreparedAndAVMBootsFromIt`, software emulation, as root in a
container, no packages): the template was made in 2 minutes 20 seconds; the guest said `installed reet dev
(unknown)`, that the setup script ran as `ubuntu` in `/home/ubuntu`, and `done`; a VM made from the template with a
24 GiB limit reached `login:` in 66 seconds and reported a root of 23G. The test runs only where
`REET_VM_DEVICE_IMAGE` names an image, so not in CI.

Not checked. Nothing here was run with KVM. No guest here installed a package or Claude Code: this container has no
network a guest may use, so `apt-get`, the GitHub CLI and Claude Code's installer in the build VM are unproven by this
change (the spike did each by hand on a real machine). The download of the stock image from its real address was not
run from the command; the file used here is the same build, with the same checksum. Whether a guest resolves names
on a host whose only resolver is a loopback stub was not tried (the spike's host resolved).

For the owner, on a machine with KVM (not run in CI): `reet agent vm prepare --agent claude`, then
`reet agent vm status` (it should say `Can host VMs: yes` and `Template: made` with the time), `reet agent vm on`,
`reet agent vm start a`. The console at `~/.reet/vms/a/console.log` should show `REET-VM: root` and `login:`. A
session in the guest is a later plan; until then `claude --version`, `gh --version` and `reet version` can be seen
only by adding them to a `--setup` script, whose output is in the lines `prepare` prints when a line starts with
`REET-PREPARE: `. Then `reet agent vm destroy a --confirm`.

Known and left. Claude Code's installer is fetched when the template is made and reet holds no checksum for it: it
is the vendor's own script, at the vendor's address, run in the guest and never on the host. A plain lock taken once
the build VM has booted lets that prepare finish (a lock with `--end-sessions` ends it). The build VM gets the machine's
CPU and memory limits and is not counted against the limit on VMs. The 30-minute limit is fixed. What MICRO-VM-1
left still stands.

From the review, left, each before the plan named. Before a sign-in reaches a VM: `--image` is not checked for a
backing file, so an image made for it could carry a file of the host's into the template; every VM from one template
has the SSH host keys made in the build VM (nothing reaches a VM's SSH yet). Before the controller shows a machine's
VMs: a build VM whose command was killed outright runs on unseen until the next prepare or a lock that ends
sessions, and `status` has no line for a prepare under way. Smaller: a lock that ends sessions in the seconds
between the guest's `done` and its power-off still makes a template; a finished build is thrown away when the
machine's VMs stay busy for 15 seconds; a failed prepare removes QEMU's own log with the rest; two prepares started
together share one download file; nothing removes an earlier `image-*.img` once the pinned image changes; the
fetch line does not say how large the download is; `apt-get` does not wait for a lock; a failed Claude Code install
reads as "setup script 1"; a home directory with a comma in its path breaks QEMU's arguments; the seed test's
"one name twice" case passes for another reason; a passt left by a VM whose QEMU died is not ended when its kept
disk starts again (the real passt ends with its peer).

Next. The later plans, in order: sign-ins handed to a VM over its channel; the capability report and the
controller's "make a VM" operation; enrolling a VM as a child of its host; ending, keeping and showing VMs.
