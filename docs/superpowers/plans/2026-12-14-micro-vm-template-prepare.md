# Micro VMs: preparing the template

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or
> superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `reet agent vm prepare`, run on a machine by its owner, makes the machine's template: a stock image, booted
once, with reet at the host's version, tmux, git, the GitHub CLI and the agents the owner names.

**Architecture:** `internal/vmhost` gains three things: a writer for the small disc a first boot reads its instructions
from, a fetch of the pinned stock image, and `Host.Prepare`, which boots a build VM from a copy of the image with that
disc attached, waits for the guest to say it is done and power off, and makes the result the template. The template
becomes a link to a dated file, so a VM keeps the base it was made from when the template is replaced.
`internal/scan/agent_vm.go` gains the `prepare` command. The controller is not touched.

**Tech Stack:** Go standard library only. `qemu-img` copies and resizes the image; nothing new is installed on the
host.

**Spec:** `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, part 1, "The template". Findings:
`docs/research/micro-vm-spike.md`. The first slice, which this builds on:
`docs/superpowers/plans/2026-12-14-micro-vm-machine-side.md`.

Later plans, in order: sign-ins handed to a VM over its channel; the capability report and the controller's "make a
VM" operation; enrolling a VM as a child of its host; ending, keeping and showing VMs.

## Global Constraints

- Everything in the first slice's Global Constraints still binds: Linux on x86-64 with KVM, no root-owned component,
  passt on a socket pair with `--no-map-gw`, nothing of the host's filesystem shared into a VM, no emulation fallback,
  no new `REET_*` setting, nothing under `internal/api`, `internal/store` or `web/` changes.
- The stock image is Ubuntu 24.04 minimal, build 20261211, the one the spike booted:
  `https://cloud-images.ubuntu.com/minimal/releases/noble/release-20261211/ubuntu-24.04-minimal-cloudimg-amd64.img`,
  SHA-256 `998917f30f02a11770923b651ee0b8526b54096b375981b4b3d1fbf232e59b60`, 244645888 bytes. reet downloads nothing
  else for a template and accepts no address or checksum from anywhere but its own code.
- No sign-in, enrolment code or other secret goes into the template or onto the first-boot disc (decided 14 December
  2026: sign-ins are handed to each VM when it starts, a later plan).
- Agents (decided 14 December 2026): `--agent claude` runs Claude Code's own installer in the build VM, as the spike
  did, and links it into `/usr/local/bin`, where reet finds it. Anything else is the owner's script, `--setup FILE`.
  reet holds no other agent's install command.
- A first boot is driven by a disc reet writes itself (ISO 9660, label `CIDATA`); no program is needed on the host to
  make it. Seen on 14 December 2026: the stock image's first boot read `user-data`, `meta-data` and `network-config`
  from such a disc, ran a file from it, and powered off, without KVM.
- reet in the template is the host's own binary, copied from the disc: the same version, and no download.
- British spelling, plain words. Stop a process by its PID; never `pkill`.

## Review Focus

1. Preparing again while VMs exist: a running VM and a stopped VM with a kept disk both keep the base they were made
   from; the old base goes only when no VM uses it. (Task 2)
2. A prepare that fails or is cut short (Ctrl-C, a closed terminal, the time limit, a failing install in the guest):
   the old template is untouched, nothing keeps running, the owner is told which step failed and where the guest's
   console is, and the next prepare starts clean. (Task 3)
3. A download that is cut short, too large, or does not match the checksum: refused, nothing kept that a later run
   would trust. (Task 3)
4. A `--setup` file that is missing, a directory, or larger than the disc can sensibly carry (1 MiB): refused before
   anything is downloaded or booted. (Task 4)
5. A template put at `template.qcow2` by hand (the first slice's handoff told the owner to): VMs made from it are not
   re-pointed at a new base. (Task 2)

---

### Task 1: The first-boot disc

**Files:**
- Create: `internal/vmhost/seed.go`, `internal/vmhost/seed_test.go`

**Interfaces:**
- Produces: `type seedFile struct{ Name string; Data []byte; Path string }` (one of `Data` and `Path`: a file given by
  `Path` is copied from disk without being read into memory) and
  `func writeSeed(path string, files []seedFile) error`. The disc is plain ISO 9660 with 2048-byte sectors: sixteen
  empty sectors, the primary volume descriptor (volume identifier `CIDATA`), the terminator, the two path tables, a
  one-sector root directory, then each file's extent. A file's identifier is its name in upper case followed by
  `.;1`; Linux shows it in lower case with neither. The file is made with mode 0600.

- [ ] **Step 1: Write the failing tests.** `TestSeedIsADiscAGuestCanRead`: write a disc with `user-data`, `meta-data`
  and a 5000-byte file given by `Path`; read it back with a reader in the test that follows the descriptor at sector
  16 to the root directory and each extent, and check `CD001`, the label, the names in order (`META-DATA.;1`,
  `PAYLOAD.;1`, `USER-DATA.;1`) and every byte of every file; where `isoinfo` is installed, also check it lists the
  three. `TestSeedRefusesWhatItCannotHold`: a name with `/`, an empty name, a name over 30 characters, two files of
  one name, and enough files to overflow the root directory's one sector, each an error with no file left at `path`.
- [ ] **Step 2: Run** `go test ./internal/vmhost/ -run Seed`; fails to build.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run**; pass. **Step 5: Commit** `Write the disc a guest's first boot reads`.

### Task 2: A VM keeps the base it was made from

**Files:**
- Modify: `internal/vmhost/host_linux.go`, `internal/vmhost/host_linux_test.go`

**Interfaces:**
- `Template()` stays `<Dir>/template.qcow2`. After a prepare it is a symbolic link to `template-<id>.qcow2` in the same
  directory; a plain file there, put by hand, still works.
- `Start` resolves the link and makes the overlay on the file it points to; `record.Base` holds that file.
- Produces `func (h *Host) setTemplate(disk string) error` (called with the VM lock held): moves `disk` to
  `<Dir>/template-<unix nanoseconds>.qcow2`, mode 0400, and points `template.qcow2` at it by making a link under
  another name and renaming it over. If `template.qcow2` is a plain file that some VM's record names as its base, it
  refuses: `These VMs were made from a template put there by hand and would lose it: <names>. Destroy them first.`
  A plain file no VM uses is replaced. Then `sweepBases`.
- Produces `func (h *Host) sweepBases()`: removes every `template-*.qcow2` that is neither the link's target nor any
  VM's `Base`. `Destroy` calls it after removing a VM.

- [ ] **Step 1: Write the failing tests:** `TestAVMIsMadeOnTheFileTheTemplatePointsTo` (the `-b` argument and
  `record.Base` are the dated file), `TestANewTemplateLeavesEarlierVMsTheirBase` (start `a`, set a new template,
  start `b`: two bases exist, `a`'s is its record's; destroy `a`: its base is gone, `b`'s and the link remain),
  `TestAHandPlacedTemplateInUseIsNotReplaced` (the refusal above, the plain file and the VM untouched; with no VM
  using it, it is replaced).
- [ ] **Step 2: Run** and see them fail. **Step 3: Implement.** **Step 4: Run** `go test -race ./internal/vmhost/`.
- [ ] **Step 5: Commit** `Keep a VM on the base it was made from when the template changes`.

### Task 3: Fetch the image and prepare the template

**Files:**
- Create: `internal/vmhost/image.go`, `internal/vmhost/image_test.go`, `internal/vmhost/prepare_linux.go`,
  `internal/vmhost/prepare_linux_test.go`
- Modify: `internal/vmhost/host_linux.go` (`boot` takes extra QEMU arguments; `StopAll` also stops a build VM),
  `internal/vmhost/host_other.go` (stubs)

**Interfaces:**
- `var StockImage = Image{URL, SHA256, Size}` with the values in Global Constraints.
- `func FetchImage(ctx context.Context, dir string, image Image, progress io.Writer) (string, error)`: the path of
  `<dir>/image-<first 12 of the checksum>.img`, downloaded if it is not there or does not match. It downloads to a
  `.part` file, reads at most `Size` bytes plus one, and keeps the file only if size and SHA-256 both match;
  otherwise it removes the part and fails with `the stock image did not match its recorded checksum` or
  `the stock image could not be downloaded: <why>`.
- `type PrepareOptions struct{ Image, Reet string; Packages []string; Setup []byte; Timeout time.Duration;
  Progress io.Writer }` (`Timeout` zero means 30 minutes).
- `func (h *Host) Prepare(ctx context.Context, o PrepareOptions) error`:
  1. takes `<Dir>/.prepare.lock` (a second prepare fails at once: `Another prepare is running on this machine.`);
  2. clears `<Dir>/.prepare` left by an earlier run, ending its recorded processes first (`sameProcess` only);
  3. `qemu-img convert -O qcow2 <Image> .prepare/disk.qcow2`, then `qemu-img resize` to the disk limit;
  4. writes `.prepare/seed.iso` (`user-data` from `prepareUserData`, `meta-data`, `network-config`, `reet` from
     `o.Reet`, and `setup` when given) and boots with it as a second read-only virtio disk;
  5. copies every console line that starts `REET-PREPARE: ` to `Progress` as it appears, until QEMU has exited, `ctx`
     is done or the time is up;
  6. succeeds only if the console holds `REET-PREPARE: done`; then, with the VM lock held, `setTemplate`, and removes
     `.prepare`;
  7. on any failure ends the build VM, leaves the template as it was, keeps `.prepare/console.log` and returns
     `The template was not made: <the guest's last REET-PREPARE line, or why>. The guest's console is at <path>.`
- `func prepareUserData(packages []string, setup bool) []byte`: a `#cloud-config` whose one script, written to
  `/run/reet-prepare.sh` and run with its output on the serial console, does in order, stopping at the first failure
  and saying `REET-PREPARE: failed: <step>`: mount the disc; install `reet` to `/usr/local/bin` and say
  `REET-PREPARE: reet <first line of reet version>`; `apt-get update` and install the packages (skipped when there
  are none); `loginctl enable-linger ubuntu` and wait for the user's service manager; run `setup` as `ubuntu` with
  `XDG_RUNTIME_DIR` set; install and enable `reet-grow.service`, which at each boot grows the root partition and
  filesystem to the disk and says `REET-VM: root <size>` on the console; empty `/etc/machine-id`; say
  `REET-PREPARE: done`. Whatever happened, the guest then powers off.
- `StopAll` also ends a build VM recorded in `.prepare` and counts it.

- [ ] **Step 1: Write the failing tests.**
  - `image_test.go`, against an `httptest` server: `TestFetchImageKeepsOnlyWhatMatches` (a matching body is kept and
    a second call makes no request; a wrong body, a body longer than `Size` and a 404 each fail and leave neither
    file).
  - `prepare_linux_test.go`, with the stand-ins of `host_linux_test.go` and a QEMU stand-in that writes the lines in
    `STANDIN_CONSOLE` to the file its `-serial file:` argument names and exits: `TestPrepareMakesTheTemplate` (the
    arguments `qemu-img` got; the disc holds `reet` and `setup`; the QEMU arguments hold the seed drive; progress got
    the marked lines only; `template.qcow2` is a link to a 0400 file; `.prepare` is gone),
    `TestPrepareFailsWhenTheGuestDoesNotSayDone` (console ends `REET-PREPARE: failed: installing tmux git`: the error
    names that step and the console's path, the earlier template is untouched, nothing is running),
    `TestPrepareStopsWhenItIsCutShort` (a QEMU stand-in that waits; cancel `ctx`: an error within two seconds, both
    stand-ins gone, the earlier template untouched), `TestASecondPrepareIsRefusedWhileOneRuns`,
    `TestPrepareClearsWhatAnEarlierRunLeft`, `TestPrepareUserDataSaysWhatTheGuestDoes` (the steps in order, no
    `apt-get` with no packages, `setup` run as `ubuntu`), `TestStopAllEndsAPrepareUnderWay`.
- [ ] **Step 2: Run** and see them fail. **Step 3: Implement.** **Step 4: Run** `go test -race ./internal/vmhost/`
  and the macOS build.
- [ ] **Step 5: Commit** `Prepare a template from the pinned stock image`.

### Task 4: `reet agent vm prepare`

**Files:**
- Modify: `internal/scan/agent_vm.go`, `internal/scan/agent_vm_test.go`, `internal/cliui/commands.go`,
  `docs/cli-reference.md` (regenerated)
- Create: `changelog.d/agent-vm-prepare.md`, `docs/handoffs/log/MICRO-VM-2.md`

**Interfaces:**
- Consumes `vmhost.FetchImage`, `vmhost.StockImage`, `Host.Prepare`, `vmhost.PrepareOptions`.
- `reet agent vm prepare [--agent claude] [--setup FILE] [--image FILE] [--config PATH]`. `--agent` repeats; the only
  name is `claude` (another gives `reet installs Claude Code only (--agent claude); install anything else with
  --setup FILE.`). `--image FILE` uses a stock cloud image already on the machine, which reet does not check.
- Refused, before anything is downloaded: while the machine is locked (`This machine is locked. Run reet agent unlock
  first.`); while the check reports anything but a missing template; a `--setup` or `--image` that is not a regular
  file, or a `--setup` over 1 MiB.
- The packages are `tmux`, `git`, `gh`, `curl` and `ca-certificates`. The setup script handed to `Prepare` is the
  Claude Code lines (download its installer to a file, run it, link `~/.local/bin/claude` into `/usr/local/bin`) when
  asked for, followed by the owner's file.
- Prints `Fetching the stock image.` (not with `--image`), `Starting the build VM. This takes several minutes.`, each
  progress line without its prefix, and at the end `The template is ready. VMs started from now on are made from it.`
  Ctrl-C, a hang-up and a termination signal cancel the context.
- `status` gains one line after `Limits:` when there is a template: `Template: made <2006-01-02 15:04>`.
- Seams, as in the first slice: `vmCheck` gains a parameter (`needTemplate bool`), and
  `var vmPrepare = func(ctx context.Context, h *vmhost.Host, o vmhost.PrepareOptions) error` and
  `var vmFetchImage = vmhost.FetchImage` are replaced in tests.

- [ ] **Step 1: Write the failing tests:** `TestAgentVMPrepareRefusals` (each refusal above, and `vmPrepare` never
  called), `TestAgentVMPrepareHandsOverWhatTheOwnerAsked` (`--agent claude --setup FILE`: the options hold this
  binary's path, the five packages, and a setup that holds the installer lines before the owner's file; with no
  `--image` the fetched path is used; the last line printed), `TestAgentVMStatusSaysWhenTheTemplateWasMade`.
- [ ] **Step 2: Run** and see them fail. **Step 3: Implement.**
- [ ] **Step 4: Run** `go test -race ./internal/scan/ ./internal/cliui/ ./internal/vmhost/`, regenerate the command
  reference, `go vet ./...`, `gofmt -l internal cmd`.
- [ ] **Step 5: Write** the changelog fragment and the handoff entry; commit `Add reet agent vm prepare to make a
  machine's template`.

### Task 5: The real thing, once

**Files:**
- Modify: `internal/vmhost/device_linux_test.go`

`TestDeviceATemplateIsPreparedAndAVMBootsFromIt`, under the same `REET_VM_DEVICE_IMAGE` and `REET_VM_DEVICE_ACCEL` as
the first device test: builds `cmd/reet`, prepares with that image, no packages unless `REET_VM_DEVICE_ONLINE` is set
(the build machine's guests have no way out), and a setup script that leaves a file; checks the progress held
`reet ` and `done`, the template is a link, then starts a VM with a 24 GiB disk limit and sees `login:` and
`REET-VM: root` with a size over 20G on its console.

- [ ] **Step 1: Write the test. Step 2: Run it** with `tcg` here and record the result and times in the handoff.
- [ ] **Step 3: Commit** `Check a template is prepared and a VM boots from it`.
- [ ] **Step 4: Owner's check with KVM**, in the handoff as not run in CI: `reet agent vm prepare --agent claude`,
  `reet agent vm status`, `reet agent vm on`, `reet agent vm start a`, and in the guest `claude --version`,
  `gh --version` and `reet version`.
