## RECONCILE-AUDIT-5: a copy of a library skill in an agent's own folder is reported, and nothing is written to Claude Code's synced (5 December 2026)

Why. Codex lists a skill twice when `~/.codex/skills` holds its own copy beside the library's in `~/.agents/skills`
(and `$name` stops working), and Pi, Antigravity and Copilot use their own copy instead of the library's. Nothing said
so (L-4, H-1). Separately, a library skill named `synced` was installed in `~/.claude/skills/synced`, the folder Claude
Code keeps its own synced skills in: the pass moved Claude Code's folder into a backup as an edited copy, and on archive
removed it (H-3).

What changed.

- `ownFolders` (`internal/scan/reconcile.go`) lists `~/.codex/skills`, `~/.pi/agent/skills`, `~/.gemini/config/skills`
  and `~/.copilot/skills`, each with its sentence. `(r *reconciler) ownCopies(home, active)` runs at the end of
  `reconcileWith`, after the four managed folders, and only reads: for each Active name it adds one `failed` entry under
  the folder's `~/` label when that folder holds an entry under the name (matched with `skillKey`). An entry that
  resolves to reet's copy in `~/.agents/skills` is not a clash (Review Focus 5).
- An own folder that is itself a folder the pass works in (for example `~/.pi/agent/skills` linked to
  `~/.claude/skills`) is not read: what is there is reet's copy, or is reported under that managed folder.
- `reservedSkillName(rel, name)`: `synced` in `.claude/skills`. In `folder`, an Active `synced` is `failed` there with
  the sentence and nothing is fetched or moved; a removal of it there is skipped; it is never listed as unknown there.
  `~/.agents/skills` and the other managed folders get it as before.
- `docs/sync-skills-between-machines.md` says a copy in an agent's own folder is reported and those folders never
  change.
- The controller needed no change: a `failed` row under a folder it does not manage is stored like any other, shows the
  machine as failed on Sync with the sentence, and does not count towards which agents the skills reach (reach reads
  only `installed` and `edited` rows); it is not offered as a new skill (only `unknown` rows are).

Checked.

- `TestReconcileReportsACopyInAnAgentsOwnFolder` (Codex and Pi copies, an Antigravity link to reet's copy, an unrelated
  Copilot skill; each agent's sentence; an own folder linked to a managed folder) and
  `TestReconcileNeverWritesSyncedIntoClaudesFolder` (Active, then archived, then neither) failed first (no
  `~/.codex/skills` entry; `~/.claude/skills/synced` moved into `~/.claude/.reet-backups`) and pass. The linked-folder
  case fails when the managed-folder skip is taken out.
- `TestReconcileSkipsUnmanagedFolders` and `TestReconcileHandlesSymlinkedFoldersOnce/Claude's folder linked to Codex's`
  now expect one more entry: `alpha` is in `~/.codex/skills` and in `~/.agents/skills` there, which is the clash this
  reports. Both still check that `~/.codex` is unchanged.
- A throwaway store test (not kept) recorded a report with an installed `~/.agents/skills` row and a failed
  `~/.codex/skills` row twice: the machine read `failed` with the sentence, Codex's reach stayed `reached`, and no new
  skill was offered.
- `go build ./...`, `go vet ./...`, `gofmt -l internal/scan internal/store`, `go test ./internal/scan -count=1`,
  `go test ./internal/store -count=1`: clean and passing.

Not checked.

- Not tried on a real machine. An own folder that cannot be read is passed over without a word.

Follow-up in the same pull request. `ownCopies` took a link in an agent's own folder to reet's copy for a clash whenever
the shared copy was not settled this pass (waiting, backing off or failed), because it compared against `r.shared`. It
now takes any entry whose resolved path lies within `r.sharedReal` (and is not that folder itself) for reet's copy.
`TestReconcileTakesALinkToReetsCopyForReetsWhileTheCopyWaits` (a Codex link to `~/.agents/skills/beta` while beta waits
for an edit to settle) failed first with a `~/.codex/skills` clash and passes.
