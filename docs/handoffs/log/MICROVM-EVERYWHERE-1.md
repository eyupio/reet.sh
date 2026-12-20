## MICROVM-EVERYWHERE-1: A reet microVM wherever an agent starts (2026-12-19)

Why. A reet microVM was offered by Start an agent for a project with a GitHub remote, and nowhere else. A project with
no remote, or work not yet pushed, could not use one, and the machine's last VM check was lost at a restart.

What was built.

- **The choice.** `vmChoice` (`web/src/lib/vmHost.ts`) is the one rule for the web and `RunsChoice.svelte` the one
  control; the Go twin `vmChoiceFor` words the same refusals for MCP and the command, and a shared JSON fixture keeps
  them equal. The machine keeps its last check in `check.json` (at most 24 h old). **In a reet microVM** is first
  everywhere an agent starts: Start an agent, the launch bar (with a new `from` slot), the board and its composer, desks,
  Factory (GitHub only) and Gaffer.
- **Copy my folder.** The host packs the folder into a tar that the guest sees as the read-only disk `reet-in`; the
  guest writes its work to `reet-out`; the host lands it beside the folder when the sweep ends the VM. Nothing crosses
  the controller. A repository gives what `git ls-files` lists plus `.git`; a plain folder is copied whole; a worktree
  or submodule is refused; a repository with no commit is a plain folder. Cap 2 GB, and about 2 GB free is needed.
  The copy's git settings (`.git/config`, and a submodule's under `.git/modules`) are rewritten with no key in them:
  no user name or token in any URL, no credential settings, no `http.extraHeader`, no URL rewrite carrying a token;
  the person's own files are never changed. Settings that are a link are refused.
  Protocol `vm-copy-v1` (`VMHost.Copy`) and `project-work-v1`.
- **Work coming back.** A branch `reet/vm-NAME`, or `reet-vm-NAME` when the person's repo has a branch called `reet`;
  a patch `FOLDER.reet-vm-NAME.patch` for a folder that is not a repository. **Changes ready** has Merge, Keep branch
  (Keep patch), Discard. Merge ignores the VM's `.gitattributes` and similar, refuses overlapping edits and conflicts,
  and leaves the folder as it was. Destroy and Remove from reet first bring a copied VM's work back and refuse, with
  the reason, if they cannot. A VM kept after a failed bring is skipped by the sweep until the person starts it again
  on Machines; it is never plain-destroyed. Once a bring has been tried and failed, Destroy and Remove accept
  `discard_work: true`: the web offers **Destroy and lose its work** (**Remove and lose its work**) behind a
  confirmation that names the folder, and the server refuses it before a bring was tried and while a session runs.
  A failed bring counts only while the VM is kept and its failure was written since: starting the VM again (on
  Machines, for a session, or found running by the sweep) forgets it, and an item left by an earlier VM of the same
  name never counts. Landing checks fetched objects with both `transfer.fsckObjects` and `fetch.fsckObjects`, so the
  folder's own settings cannot turn the check off (git checks a bundle's objects only from about 2.48).
  The project a copy was made from cannot be removed or moved while the copy's work is away (`project_has_copy`),
  and the sweep keeps a temporary one until then.
- **The guest's work unit.** `reet-work.service` runs take-work and give-work with `Environment=HOME=/root`, as the
  bridge's unit does since VM-FENCE-2: without a HOME every `reet agent` command exits at once. A test now requires a
  HOME in every unit of the template that runs reet.
- **From Claude.** MCP `reet_start_agent_session` (one tool; Gaffer's own copy is deleted) answers `starting`, then
  `started` or `failed` for the same `request_id`, and never makes a second VM. Starts are held in memory, so each
  accepted start's `request_id` is also kept in the store (`session_start_requests`, kept 30 days) before any VM is
  made; after a restart, asking again with it, with or without `confirm`, is refused with "reet restarted while the
  session was starting." and starts nothing. `reet_start_outcome` takes `each_in_vm`. `reet agent session start` posts
  to the new machine route `POST /api/v2/sync/sessions`.
- **A terminal in a microVM.** Workspace New terminal, Home's New terminal, a desk's New shell and Split on another
  machine. With a project or folder: GitHub first or Copy my folder, VM preselected. A home-folder shell gets an empty
  VM, On the machine preselected. An empty VM is removed when nothing uses it. Web only: MCP and the command do not.

Rulings against the spec (the plan lists 11, P1 to P14 after the pre-flight). The ones to know:

- The host refuses a directory that is not a saved project, resolving it as every launch does.
- Copied projects' sessions start in the copy itself, with no worktree, so the work lands on one branch.
- Factory surfaces offer GitHub only; Copy my folder is for single sessions.
- Gaffer's tool is MCP's tool, behind Gaffer's Ask me gate. A repeat ask naming a known request id is a read.
- The guest hands work over by a ref outside `refs/heads`, and does not switch its own branch.
- `vmGone` drops 403 entirely, so a live VM is never forgotten on a codeless refusal.

What was checked. Unit and node tests for each task, browser suites for the web pieces, reviews after each task, three
fix waves, a final whole-branch review and one more fix wave after it. The whole check ran at the end: `npm run check`
and build, `mcp` tests, `go vet ./...`, `go test ./...` (without `-race` here: the race build of `internal/api` alone
runs past 60 minutes on a 4-CPU container, and CI's race shards run it), the browser suites, and the docs build.

What was not checked.

- **Real QEMU/KVM was never run in this work.** Everything the guest does is checked by unit tests only. The KVM checks
  to run: `reet agent vm prepare` again (the hand-over ref and the work unit's HOME changed, so templates prepared with
  earlier builds of this branch must be prepared again); `reet-work.service` active in a booted guest, with
  `journalctl -u reet-work` free of "neither $XDG_CONFIG_HOME nor $HOME are defined"; a timed copy near 2 GB (the
  2m45s make window must hold pack, boot, unpack and enrol); a copy-and-bring round trip; an empty VM booting and being
  destroyed by the sweep; `claude -p` in a fenced VM; a guest give past a stale index lock; Stop racing a local start;
  `scripts/vm-fence-checks.sh`.
- The one-off failure of `TestAHeldSkillThatIsSwitchedOffIsMarked` in a full `internal/api` run was not reproduced.
- A merge restores the folder only when git fails on its own; a time-limit kill only says the folder may be part-merged.

Follow-up (the ledger's deferred minors still open, one line each).

- Copy: edits inside a submodule are not carried (documented); a nested repository's listing error is dropped and the
  whole folder copied; the room check is at make time only (two makes can both pass, and the VM's own disk is not
  counted); landing writes up to about 4 GB more than the room check counts (the temporary copy and the fetched pack).
- Landing: work items are keyed by VM name, which can be reused; the API stores `Branch` from a clean bring without
  checking its name; any transient failure making `reet/vm-NAME` lands as `reet-vm-NAME`; project-work refusals are
  not audited.
- Sweep: the temporary-project lock is shared across accounts and its comments say otherwise ("only the sweep takes
  it" is stale); `bringByHand` checks use before its claim, not again under it; a timeout says "took too long" when the
  controller cancelled for another reason; a refusal depends on the words "again on Machines" in another sentence;
  a session started between the discard check and the destroy is destroyed with the VM (the sweep has the same gap).
- Sessions API: an empty project name gives " has no GitHub remote." (as the web does); "Nothing was started." is
  stripped by a string replace inside another function's error; the fallback reason is worked out twice; Gaffer's
  error paths lack tests; "reet restarted while the session was starting" is also said after the 10-minute in-memory
  expiry; the prune of `session_start_requests` has no index.
- Web: the VM freeze that stops a retry making a second VM (A7) lives only in the browser's storage; a composer VM item
  moved to an offline machine is saved as On the machine without saying so; the composer offers "or choose Latest
  from GitHub" when the Code group is not drawn; Start an agent hides the VM's why for any blocked reason, and its
  clone hint's `aria-describedby` may point at nothing; the bar's `from` slot shows a one-option picker for a
  folder-only project; the bell's Open scrolls to a collapsed Waiting for you; nothing is said when a 404 re-read
  still holds the item.
- Terminals: a shell with pipelines true is offered a VM that Go refuses (no caller passes both); Home shows the choice
  only when the machine offers a VM; the empty VM and its desk tab are named `ubuntu`; the fallback sentence is written
  three times; no test for an empty VM disconnected or inside its 30-minute wait; a desks failure seen once is not the
  one in `flaky-tests.md` (unconfirmed, its log not kept).
- Comments: `ErrTooLarge`'s doc comment sits above `ErrNoRoom` (`internal/vmhost/work.go`); a stray doc comment is
  stacked above `vmGone`'s (`web/src/lib/cloneForStart.ts`).
- Tests: one test stacks git wrappers on `PATH`; another spins until the package timeout if broken.
