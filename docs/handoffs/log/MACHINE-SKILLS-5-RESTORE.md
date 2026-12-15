## MACHINE-SKILLS-5-RESTORE: the real pilot, then Restore previous version (15 December 2026)

### What changed

After a confirmed update of one Core skill on one machine, the receipt offers **Restore previous version**. The
review names the machine, the folder, the revision installed now and the one that comes back, and says Core stays
pinned where it is. On confirm, the connector moves the live folder to
`~/.agents/skills/.reet-core-backups/<restore-id>/previous` and moves the folder the update kept
(`.../<update-id>/previous`) back into place. Nothing is copied from the library and nothing is deleted.

- **Store** (`internal/store/store_skill_core_restore.go`): one row per machine in `skill_core_restores`, tied to
  the owner, the enrolment, the skill, the confirmed update receipt and both revisions' digests. A request is
  refused for a VM child (`ErrRemoteNotFound`), a wrong or unconfirmed receipt, wrong revisions, a stale report,
  a local edit already reported, or while a Core addition or another restore is live. On `restored` only the
  machine's installed revision moves back; the Core pin is not touched.
- **API** (`internal/api/skill_core.go`, `skill_reconcile.go`): `GET` and `POST /api/v2/sync/skills/core-restore`.
  The connector's existing claim, validate and result routes carry it, offered only to a connector that sends
  `X-Reet-Core-Restore: 1`. An older connector is never offered a restore, and the receipt ends `unconfirmed`.
- **Connector** (`internal/scan/core_update.go`, `core_add.go`, `agent.go`): `placeCoreRestore` uses the update's
  no-replace moves. It needs local write consent and an unlocked machine, checks both folders against the digests
  at claim and again around each move, refuses an occupied or symlinked path, and moves back what it moved if the
  second step fails. States: `restored`, `local-changed`, `backup-changed`, `check-backup`, `occupied`, `blocked`,
  `failed`.
- **UI** (`web/src/lib/sync/SharedSkillComparison.svelte`): the button, the review and the restore receipt, in the
  update review's own pattern. The update receipt reads "Updated, then restored to the previous version." once
  put back.

### The pilot, lane by lane

All data was synthetic (`pilot-one`, `pilot-two`, `pilot-three`), on machines made for the run and thrown away after
it. No production machine was touched. The lab ran as a temporary workflow on GitHub-hosted runners (image
`ubuntu-26.04`, `/dev/kvm` present, QEMU 10.2.1, passt 0.0~git20260120): one runner held an accounts-enabled
controller behind a short-lived public HTTPS tunnel, a second was the VM host. The workflow and its scripts
(`.github/workflows/pilot.yml`, `lab/pilot/`) are at commit `8dc1588a0d04bc35898ee22a5391bbd8da98f5c2` and were
removed before this pull request was ready.

Order, as it happened: the standalone lane passed on the commit before Restore (`42e72b5f56d7`). The VM lane was
still failing for lab reasons then (below), and Restore was written while it was being fixed. Both lanes first
passed together on a head that already held Restore: run
[49502040501](https://github.com/eyupio/reet.sh/actions/runs/49502040501), build `pilot-8dc1588a0d04`, the same
commit reported by the controller, connectors A and B, the VM host, the template and the guest.

**Standalone connectors (real runners, passed).** A and B were enrolled by code in separate containers with their
own hostnames and homes. Both ends showed the private connection `connected`, at the start and at the end (the
controller reports its path as `unknown`). B is Backup only, A follows Core.

- Three skills saved from B and pinned. Batch on A: `pilot-one` added, `pilot-two` added, `pilot-three` skipped as
  `occupied`, its folder intact. The two additions match the saved revisions byte for byte, modes included.
- Clean update of `pilot-one`, receipt `52O3C7WN6DNEYCPOYM4KJR77XG`, `661920b3…` to `7326c015…`: the previous folder
  and the new install both match their revisions, scripts still 0700.
- Restore of that update: a tampered backup ended `backup-changed` and a late edit `local-changed`, each with
  nothing moved. A clean request, receipt `VLN3VB3JH5ZS6E7EL4JFUKC3MM`, put `661920b3…` back, kept `7326c015…` under
  the restore's own folder, left Core unchanged, and a second request on the spent receipt answered 409.
- A late local edit on `pilot-two` ended `local-changed` and survived another cycle.
- B's skills digest before and after: `33050a69a02009669dc9be2f0c5c11b5d8a6eb6561b2aefd83de5c1615b888be`.

The same lane also passed locally in one container with the Restore build, without the private connection (the relay
is not reachable from there).

**Real guest (KVM runner, passed).** `reet agent vm prepare`, `on`, `start`, `stop`, `start`, `stop`,
`destroy --confirm`, all through Reet's own CLI on a code-enrolled host with write consent.

- The template holds the pinned build. The guest booted under KVM (`virt=kvm` from inside it), enrolled once as
  `<name>.pilot-host`, reported the pinned commit, and its own `reet agent status` said the private connection was
  `connected`.
- It is listed under the host's VMs only: not in the machines list, machine health or the terminal machine list.
- Its skill mode followed the host both ways, and setting its own answered 409 "A VM takes its skill mode from its
  host."
- Refused for the child: explicit backup (409), use this version (404), reviewed Core addition (404), reviewed
  restore (404). After the four: no import queued, Core and the add and restore receipts of both child and host
  unchanged, the host's skills folder and the guest's skills folder (digest read from inside the guest) unchanged.
- After stop and start: same machine id, same agent id, same name, a new boot id, still one enrolment.

One thing was added to the stock template for the lab only: a `--setup` script installing a small unit that prints
the guest's boot id, machine id, virtualisation, agent id, private connection state and skills digest to its serial
console. That is how the guest's side was read without a session into it.

**Browser fixtures (passed).** `web/tests/core-skills.e2e.mjs` against the production bundle at 320 px dark, 390 px
light and 1440 px dark, touch and keyboard, including focus, a stale 409, the exact request body, the receipt, the
spent state and `backup-changed`. `npm run check` clean.

**Handset (not run).** No physical Android device was reachable from this session. Nothing here is evidence of the
handset.

**Go.** `go vet ./...` clean; `internal/scan`, `internal/api`, `internal/store` and `internal/vmhost` pass in full.
New: `internal/scan/core_restore_test.go` (fourteen placement cases, one checked by removing the guard and seeing it
fail), the restore section of `TestCoreAddOneEnrolmentEndToEnd`, and the VM refusals in
`internal/api/vm_listings_test.go` and `internal/store/store_vm_listings_test.go`.

### Found on the way

- **A VM host whose only resolver is a loopback stub cannot build a template.** passt runs with the gateway
  unmapped, so the guest gets no resolver, `apt-get update` fetches nothing and still exits 0, and the build stops
  at "installing tmux git gh curl ca-certificates". [MICRO-VM-2](MICRO-VM-2.md) lists this case as untried; it is
  now known to fail. The lab pointed the runner's `/etc/resolv.conf` at the real upstream. Nothing in the product
  was changed, and `reet agent vm status` does not warn about it. Worth its own change.
- The first VM failure was the lab's own: a pipe to `grep -q` closed early and killed `prepare`.
- The public tunnel was rate limited on the first two runs; the workflow tried providers in turn and accepted one
  only once the controller's version came back through it.

### Not checked, and limits to know

- Physical Android. Text zoom in the browser suite. The controller's view of the guest's private connection (only
  the guest's own status was read).
- The VM lane has not passed on a build without Restore. The restrictions it proves are from
  [MICRO-VM-6](MICRO-VM-6.md) and were not changed here.
- A restore needs the previous revision still in the library; if it was reclaimed the request is refused. The next
  Core request on a machine erases its earlier update receipt, and with it the offer to restore. Backup folders
  are still never pruned. No automatic restore, bulk restore or per-machine pin.
