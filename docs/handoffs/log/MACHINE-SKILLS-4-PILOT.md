## MACHINE-SKILLS-4-PILOT: prove reviewed Core changes, then add reviewed restore (15 December 2026)

### Where to resume

Backup preserves what exists. Core sync keeps selected machines consistent with explicit version pins. Neither grants
permission to overwrite a local edit. Existing sync is unchanged, and no production fleet work is part of this pilot.

- [#1134](https://github.com/eyupio/reet.sh/pull/1134) shipped portable single-skill recovery. [#1137](https://github.com/eyupio/reet.sh/pull/1137),
  [#1140](https://github.com/eyupio/reet.sh/pull/1140) and [#1143](https://github.com/eyupio/reet.sh/pull/1143) added the preview,
  machine modes and exact Core pins. [#1147](https://github.com/eyupio/reet.sh/pull/1147) shipped reviewed batch add.
- [#1154](https://github.com/eyupio/reet.sh/pull/1154) shipped one reviewed update on one machine, with the prior folder
  under `~/.agents/skills/.reet-core-backups/<receipt-id>/previous`. It does not prune those folders.
  [#1165](https://github.com/eyupio/reet.sh/pull/1165) shows where to find that backup; it does not restore it.
  An uncertain receipt is not proof the backup exists. See [update](MACHINE-SKILLS-3-UPDATE.md) and
  [recovery guide](MACHINE-SKILLS-3-RECOVERY-GUIDE.md).
- Go and browser fixtures passed. The published connector rehearsal used two enrolments, hostnames and homes on one
  Linux kernel. It showed an occupied destination skipped, the other connector unchanged, a clean update retaining
  the previous files and a late local edit left intact. That was not a native Reet micro VM run, a full standalone
  deployment or a physical Android test. The separate three-guest Multipass kit was only dry-run tested.

### Pilot: use Reet micro VMs first, and keep a valid control

Read [the design](../../superpowers/specs/2026-12-13-micro-vm-sessions-design.md),
[VM listings and restrictions](MICRO-VM-6.md) and [guest enrolment](MICRO-VM-7.md). Fetch current main and inspect open
PRs. Pin one build for the controller, host connectors, template and guest connectors; record the actual versions.
The earlier released rehearsal build `0a8c412093eee4df089aa7428f04f6bcfbacd36d` predates the merged guest enrolment
work. Do not reuse it for this lane or trust a rolling tag without checking the resolved commit. Use a verified
published build incorporating both tracks, or build the exact current commit with the production UI.

Use a disposable Linux/KVM host with QEMU and passt available to the connector's user, an isolated accounts-enabled
test controller reachable from the guest at an address not on the VM host itself, and a code-enrolled host, not a
personal token. Use synthetic skills and test accounts; no real provider sign-ins, credentials, production data or
changes to an existing host's VM template, lock, network or enrolment. If suitable infrastructure is unavailable,
record the precise blocker and keep the native VM result pending. Do not bypass host reachability or security checks.

1. **Native Reet VM lane.** Check `reet agent vm status` and current [CLI help](../../cli-reference.md). On the
   disposable host, use `reet agent vm prepare`, then `reet agent vm start NAME` with a fresh run-specific name;
   no model or agent sign-in is needed. This is the host-local CLI path from #1170/#1171/#1176. At handoff,
   [#1177](https://github.com/eyupio/reet.sh/pull/1177) was open and did not implement session launch; do not depend
   on Factory, the controller creating a VM, or a browser start button. Confirm the real guest enrolled as a child,
   came online and appears only under its host. Confirm private transport independently of inventory (use the
   owning private connection, or an authenticated harmless hostname check if the build supports a guest session).
   Check a stop/start does not create a second enrolment. A booted VM is not necessarily an enrolled or connected VM.
2. **Use the child for the tests it can legitimately pass.** While the guest is running, prove that it inherits
   the host's skill policy, is not counted as a separate machine or offered as a skill source or Core target,
   and that an attempted explicit child import or Core apply via the normal controller contract is refused in
   the lab. Verify no queued change and no files or library state changed. Exercise allowed existing skill
   delivery only if the build and chosen policy support it; do not assume a queued update fans out to the child.
   A Reet-managed child is not a standalone Backup only source or Follow Core target. Do not relax that boundary
   to make the test pass. Repeat the same boundary assertion for restore when implemented.
3. **Positive control: two standalone enrolments.** Use two disposable Linux connectors, independent of any
   Reet-managed child identity, against the same isolated controller/build where practical. Native Reet micro VMs
   complement this lane; they do not replace it. If needed, the previously prepared Multipass kit is a separate
   fallback for standalone connectors; refresh its pin and prerequisites before booting it. Keep the Android path
   private. If the physical handset isn't available, run phone-sized Playwright and report the handset check as
   pending, not passed.
4. **Positive acceptance from Machines, preferably on Android.** B is Backup only; A is Follow Core. Save and pin
   three synthetic skills from B. On A review a batch; make one folder occupied before placement. Confirm two exact
   adds and one skip, preserve the competing folder, and compare B's digests before/after. If the controller
   rejects stale preview before the connector sees the batch, record it separately and re-run the late-placement
   case. Then pin a newer revision and approve a clean update on A. Compare bytes and executable modes for the new
   install and the previous folder, and check that the receipt names A and the exact previous revision. Repeat with
   a local edit after preview; it must survive without a replacement. Confirm actual private connectivity on the
   code-enrolled standalone connectors, not just green inventory.
5. Record controller/host/guest versions, capabilities, each lane's pass/fail/not-run, relevant sanitised receipt
   evidence and exact blockers. Keep evidence of actual guest boot and actual handset separate from fixtures. Stop
   or destroy only the named lab resources created for this test. A destroyed VM's enrolment record may remain on
   older builds; use unique names and clean up through supported test-controller controls only.

### Next implementation: Restore previous version

After the pilot passes, add a reviewed action to the confirmed update receipt for **one skill on one machine**.
If the pilot is blocked, continue the repeatable test harness and design as needed, but do not ship a restore
based only on the fixture or silently substitute host execution for a VM test.

- Preview the exact machine, skill, active and previous revisions, target folder and what happens to the current
  copy. Confirm once or leave it alone. Keep Core's shared pin unchanged; no fleet fan-out or standing permission.
  Make it clear that restoring an older version changes this installation, not Core or an already running agent.
- Tie the request to the owner, exact enrolment, skill, confirmed receipt, and verified current and previous
  content. Gate on a new connector capability and local write consent. Refuse a VM child, stale or uncertain
  receipts, missing or tampered backups, local edits, path escapes and symlinks, offline/locked or incompatible
  connectors, changed scope or a racing writer. Recheck at claim and immediately before placement.
- Reuse the staged no-replace approach in `internal/scan/core_update.go` where it fits. Preserve the current
  folder separately before replacement; keep a recovery path even if interrupted and never overwrite a competing
  path. Record the actual restored, skipped or unconfirmed state, with recovery guidance where needed. Do not
  execute any skill. No automatic restore, removal, backup pruning, bulk apply or per-machine pinning in this slice.
- Start at `internal/api/skill_core.go`, `internal/store/store_skill_core_add.go`, `internal/scan/core_update.go`,
  `web/src/lib/sync/SharedSkillComparison.svelte` and `web/tests/core-skills.e2e.mjs`. Use Ponytail for the smallest
  complete change; use Impeccable with the product context for review and receipt UI. Verify success and refusal
  with focused store/API/connector regressions and production-bundle browser tests (320/390 px and desktop,
  light/dark, keyboard/touch, focus and text zoom). Repeat the positive and VM-boundary acceptance lanes before
  reporting the change ready. Add a handoff and user-visible changelog fragment; keep unrelated VM lifecycle work
  in its own PR.
