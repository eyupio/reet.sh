## VM-CLEAN-UP-1: reet microVMs end with their work, a schedule catches the rest, and a person sees them all (25 December 2026)

Why. The owner's New Factory outcome was refused with "The machine has 0 free microVM places", nothing on the page
helped, and choosing **On the machine** after **Back** still said it. Three causes. (1) A pipeline's own worktrees were
read as work in its VM's clone, so every finished pipeline's VM was kept for good, though its outcome was over. (2) The
page counted shut-down VMs as taking places; the controller does not. (3) An effect set **Runs** back to the microVM on
every new read of the machines, which the page makes every ten seconds while it is held.

Decided by the owner: a microVM is for one thing, so it goes as soon as nothing uses it, **with work that is not on
GitHub**. This replaces the rule that a VM holding work is kept (`changelog.d/vm-kept.md` and `vm-ends-itself.md`, both
unreleased, now say the new one).

What changed.
- `sweepDoneVM` destroys a VM the second time, five minutes apart, that it finds nothing using it. A pipeline that can
  still be tried again keeps its VM's disk, shut down after 30 minutes, until its outcome is put away. A copied folder's
  VM still brings its work back first and stays if that fails. A VM a person started again gets 30 minutes.
- `maintenance_vms.go`: a second scheduled task beside the worktrees', on unless turned off, every day, for VMs reet
  made and nothing has used for 7 days. Its first run ever only counts, because the VMs kept under the old rule were
  promised their disk. One started again keeps its 30 minutes there too (a review finding). `GET /api/v2/maintenance/vms` lists every VM with what uses it or why it is still there.
- **Account → Maintenance** has a **MicroVMs** card (`MaintenanceVMs.svelte`): pick, confirm, destroy one at a time
  through the route Machines uses, with each refusal on its own row. It sends `unused`, so the controller refuses one
  that came into use, looked at as that VM's turn comes (a review finding: the page's own look was one for the batch).
- The outcome form counts only VMs that take a place, keeps **On the machine**, and offers **Run on HOST itself** and
  **Clean up microVMs** beside the reason.
- Every hint that promised unpushed work is kept now says it goes, and ending a session on a VM warns first.

Checked. `go test` for `internal/api`, `store`, `gaffer`, `backup` and `lifecycle`; the web unit tests, type check and
build; the browser suites `gaffer-outcome`, `account-maintenance` (new, in `ci-terminal-ui.txt`), `vm-start`,
`add-project-github`, `machine-vm-host`, `sessions`, `session-workspace`, `session-end-gaffer`,
`terminal-organisation`, `terminal-lifecycle`, `calm-session` and `tablet`. The two new outcome cases fail on the old
page. Not tried on a real machine: no VM was destroyed on a live host for this.

Reaches. The controller and its web page. Machines need no new reet.

Next steps. After the deploy, look at **Account → Maintenance** on dev: `vm-399d` and `vm-9ee5` on PROD_Snicket, kept
under the old rule, should be listed and ticked. Destroy them there, or the schedule's second run does.
