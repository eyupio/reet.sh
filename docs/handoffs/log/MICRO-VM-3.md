## MICRO-VM-3: a machine's owner names keys and tokens, and each VM is handed them at its start (14 December 2026)

Why. The third slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Sign-ins"), and
the first half of what was decided on 14 December: the proven sign-ins first, API keys and the GitHub token, handed
to each VM when it starts and never put in the template. Still no controller change. The plan is
`docs/superpowers/plans/2026-12-14-micro-vm-sign-ins.md`.

What changed.

- A sign-in is one named value: a name such as `GH_TOKEN` (capital letters, digits and `_`, 64 at most) and one line
  of text of at most 8192 bytes. A machine names at most 16. reet reads no agent's own files to find one: the owner
  gives each value, so what a VM may have is exactly what was typed for VMs.
- `reet agent vm signin set NAME` asks for the value at a prompt that does not echo, or reads it from a pipe
  (`gh auth token | reet agent vm signin set GH_TOKEN`). It is never an argument. `signin remove NAME` takes it away.
  The values are kept in the machine's private enrolment file, beside the machine's own secret, and `status` shows
  the names only.
- `reet agent vm start NAME`, once the VM has booted, connects to the VM's own channel (a socket in the VM's private
  directory) and waits up to two minutes for the guest to ask. It answers with the values, and says `Handed over:`
  with the names once the guest says it has them. A guest that never asks, and an owner who presses Ctrl-C, leave a
  running VM without them, and `start` says which.
- The exchange (`internal/vmhost/signins.go`): the guest asks, the host answers, the guest says it has them. The host
  sends nothing to a guest that has not asked, reads no more than a short line at a time from it, and acts on nothing
  else it sends.
- The guest's half is reet itself: `reet agent vm take-signins`, run as root at boot by `reet-signins.service`, which
  `prepare` now puts in the template. It writes the values to `/run/reet/signins.json`, for the VM's user alone.
  `/run` is memory, so a stopped VM's kept disk and the template hold none, and they are handed again at each start.
  It prints the names on the VM's console.

Decided on the way, and open to being changed.

- Nothing in a VM uses the values yet. No reet agent runs in a VM until the enrolment slice, which is where the
  guest's reet gives them to the sessions it starts, as environment variables of those names.
- A hand-over that fails is not a failed start: the VM is running, and the owner is told it has none.
- With nothing named, `start` does not wait and the guest gives up after a minute, saying so on its console. A
  guest's port reads as empty at once while no host is connected, so the guest keeps asking through that.
- The guest says it has the values before it writes them down, so `Handed over:` means received. Writing a file
  under `/run` as root is not expected to fail; if it did, the guest's console and journal would say why.
- Setting or removing a sign-in is allowed on a locked machine: it is the owner's own act on the machine, and a
  locked machine starts no VM.

Checked. Unit tests, with the race detector: two values with quotes, `$`, `=` and non-ASCII letters crossing a
channel unchanged; a guest end that sends a megabyte with no line end and lines that are almost the question, to
which the host sends nothing; a cancelled wait and a closed channel; answers that are not sign-ins, which the guest
refuses without repeating a value and without saying it has them; each refusal of `signin`, none repeating the
value; `status` never holding a value; `start` handing over what is named, and saying when the guest took none; the
guest's command writing a file of mode 0600 and replacing it whole at the next hand-over. `go vet ./...`; `gofmt`;
the packages build for macOS.

A real guest, without KVM (`TestDeviceATemplateIsPreparedAndAVMBootsFromIt`, software emulation, as root in a
container), passed on its fourth run: a template is made, a VM from it reaches `login:`, the host is told the guest
has its two values (one with spaces, `$` and quotes) 1m11s after the start, and the guest's console then names both
and shows neither value. The three runs before it found what no unit test could:

- A unit started at boot has no `HOME`, and reet does not start without one, so the guest's command ended at once
  and the host waited out its limit. The unit now sets one.
- The unit wrote to the serial console it had opened itself. Starting the serial login hangs up everything that had
  the console open before it, so the hand-over worked and the guest's line saying so was lost. The unit's output now
  goes through the journal to the console (`StandardOutput=journal+console`), and is in the guest's journal as well.
- The test read the console the moment the host heard the guest had its values, which is before the guest has written
  them down and said so. It now waits up to a minute for the line.

After the review the test connects late on purpose, 25 seconds after the guest's unit starts, and passed again: the
guest was still asking. That the guest read its port as empty before the host connected is reasoned from the kernel's
documented behaviour and the spike's note, and was not observed directly.

Review. One fresh reviewer read the whole branch: nothing critical. Put right, each with a test that failed first:
a guest that read its port before its host had connected gave up at once (so a VM with nothing named had a failed
unit at every boot, and a fast boot could lose its hand-over); a value of 4095 bytes or more typed at the prompt was
stored cut short without a word, and is now refused with the advice to pipe it in; a value typed with the name by
mistake (`signin set NAME=value`) was repeated in the refusal. Ctrl-C while `start` waits has a test now.
The automated review on the pull request added one: a guest that asked twice before the first answer reached it could
say it had its values while the host sat writing a second answer, and the host never heard it. Answers are now written
apart from the reading.

Not checked. Nothing here was run with KVM. No session used a value, since none runs in a VM yet. Whether Claude Code
and the GitHub CLI take these values from the environment in a session reet starts was not tried here: the spike
handed the same values over the same kind of channel and both worked from their own settings files.

For the owner, on a machine with KVM (not run in CI): `reet agent vm prepare` again, so the template has the unit;
`gh auth token | reet agent vm signin set GH_TOKEN`; `reet agent vm status` (it lists `GH_TOKEN`);
`reet agent vm start a`, which should end `Handed over: GH_TOKEN.`; `grep REET-VM ~/.reet/vms/a/console.log` should
show `REET-VM: sign-ins GH_TOKEN`. Then `reet agent vm destroy a --confirm`.

Known and left. A hand-over that begins while another start holds the machine's lock waits up to 15 seconds for it and
then fails. When a VM stops while `start` waits, the line that says so also says it is running. With nothing named, the
unit holds the guest's `multi-user.target` for its minute. A name such as `LD_PRELOAD` is allowed, which the slice that
gives values to sessions must refuse. The values are in the enrolment file as text, as the machine's own secret is:
whoever reads that file has them. An older reet that rewrites the enrolment drops them with the other VM settings, and
they must be set again. Every VM on a machine is handed every named value; choosing per VM comes with the controller's
side, if it is wanted. A value changed on the host reaches a running VM only at its next start. QEMU, which runs as
`nobody` on a root agent, carries the values between the socket and the guest. What MICRO-VM-1 and MICRO-VM-2 left
still stands.

Next. The later plans, in order: the capability report and the controller's "make a VM" operation; enrolling a VM as
a child of its host, where the guest's reet reads `/run/reet/signins.json` for its sessions; ending, keeping and
showing VMs. A subscription login's access token is a separate spike.
