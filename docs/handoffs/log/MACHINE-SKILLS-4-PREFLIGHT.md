## MACHINE-SKILLS-4-PREFLIGHT: record the standalone rehearsal and native VM blocker (15 December 2026)

**Restore is still gated.** Resume [the pilot](MACHINE-SKILLS-4-PILOT.md) with the real guest.
The checks used df68f1f4 (#1178). Main has since gained #1177 (b577c804). Repeat on a fresh pin.

- **Native VM blocked.** On a fresh code enrolment, `reet agent vm status` found no /dev/kvm,
  qemu-system-x86_64, qemu-img, passt or template. The lab controller was on loopback.
  Need a disposable Linux host with KVM access for the connector user, QEMU and passt, and
  an isolated accounts controller reachable off that host. Verify one build across controller,
  host, template and guest. No prepare, start or host fallback. Boot, child enrolment, private
  transport, restart identity, policy, listing and refusals on a running child remain unverified.
- **Standalone rehearsal passed twice.** Two code-enrolled CLI processes with separate homes on
  one Linux kernel each reported a private connection over a local encrypted relay. The controller
  used the accounts API in a Go test server at the same source revision. The CLI with the production UI
  was pilot-df68f1f4, Linux amd64, SHA-256
  `cfea58fd71f7b9822daa72bf3796674e04439dc3a534faad0928f4f69244890a`.
  The harness used HTTP for review and seeded subsequent revisions in the test library store.
  Keep B running through backup review as a restart expires the preview. Allow one poll per choice.
- A (Follow Core) added two exact pins and skipped an occupied folder created after approval.
  A's receipt `OL72O5BOVHFZ242KMLNZ7LVB5V` confirmed the update from
  `b98a752146460ca3f55e685bef057616` to `5150f8ff366071dab1eebaa79f6eb0b7`.
  The install and retained previous folder matched both manifests, including executable scripts
  with mode 0700. A second approval followed by a local edit returned `local-changed` and the edit
  survived another poll. B (Backup only) kept the same skills tree digest across paths, modes,
  sizes and bytes. Both runs produced SHA-256
  `4db4a5ebd13f56d08542ae322d7e09b13d76b1b31402c78d0f38f56f6326f604`. Only synthetic files were used.
- **Fixtures passed.** A controller fixture kept a child under its host through both policy changes.
  Explicit child import returned 409 and Core apply 404 with no import queued, no Core receipt and
  unchanged Core options. The import refusal is generic and the fixture lacks live guest inventory.
  The production bundle passed machine-vm-host and core-skills in Chromium.
- **Physical Android pending.** No attached handset or private device endpoint was available.

### Continuation prompt

```text
Continue Machines & Skills in eyupio/reet.sh. Fetch main and check open PRs. Read AGENTS.md,
docs/handoffs/log/MACHINE-SKILLS-4-PILOT.md and docs/handoffs/log/MACHINE-SKILLS-4-PREFLIGHT.md
in full. Use Ponytail for coding and Impeccable with the product context for UX and UI.

Start with the real guest. Use synthetic data, an isolated accounts controller reachable off the
VM host, and a disposable code-enrolled Linux/KVM host with QEMU and passt. Pin and verify one
commit across controller, host, template and guests. Use Reet's native CLI to check agent vm
status, prepare the template and start a uniquely named VM. Verify child enrolment, an owning
private connection, stable identity across stop/start, inherited skill policy and listing only
under its host. Verify explicit child backup and reviewed Core apply requests fail and leave
queues, files and library unchanged. Never relax the boundary or fall back to host execution.
Do not touch production machines. Clean up only lab resources created for this run.

Repeat the independent positive test from Machines with two separate code enrolments. Prove
private connectivity for both. B is Backup only and A is Follow Core. Save and pin three synthetic
skills from B. Occupy one folder after approval on A. Verify two exact adds, one skip and the
competing folder intact. Verify a clean update preserves the previous revision, bytes and modes,
then an edit made after the next approval survives placement checks. Compare B's digests before and after. Use physical
Android when available. Report fixtures, standalone, real guest and handset evidence separately.
If blocked, record the exact prerequisite and continue independent checks. Keep Restore gated.

Only after the pilot passes, implement Restore previous version from a confirmed update receipt
for one skill on one machine. Preview the machine, folder and both revisions. Preserve the current
copy, refuse stale evidence, local edits, races and VM children, and leave Core's pin unchanged.
Follow all safeguards in MACHINE-SKILLS-4-PILOT.md. Add regression tests, repeat the pilot including
child restore refusal, and open a focused PR with evidence. Monitor current-head checks and
conflicts. Merge only when green and authorised.
```
