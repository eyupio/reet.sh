## OWN-COPY-REMOVE-1: a person can remove a copy from an agent's own skills folder, one copy at a time (15 December 2026)

Why. Sync reported a library skill duplicated in `~/.codex/skills`, `~/.pi/agent/skills`,
`~/.gemini/config/skills` or `~/.copilot/skills` and asked the person to delete it by hand. The old sentence promised
reet would never change those folders, so there was no way to fix it from reet.

What changed.

- `POST /api/v2/sync/skills/remove-copy` (`internal/api/skill_reconcile.go`) takes an agent, one of the four own
  folders and one skill name. The folder must be one of the four and the name one plain path element; anything else
  is a 400. It queues the request in `own_copy_removals`, and the next poll from a connector that advertises
  `X-Reet-Remove-Copies: 1` hands it to the machine once; an older connector leaves it queued rather than consuming
  work it would ignore. The route is a normal machine action, like Retry and a Core addition: the machine does the
  work, behind the same allow-apply, lock and home-ownership checks as the rest of a reconcile.
- `internal/ownfolders` holds the four own folders and their sentences, so the scan and the API agree on them. The
  scan's `ownFolders` is now `ownfolders.All`. The sentences end "Remove that copy, or delete it yourself." and no
  longer promise that reet never changes the folder.
- `removeOwnCopy` (`internal/scan/own_copy.go`) runs on the machine. It refuses a name that is not one path element,
  a link, a path that resolves outside the folder, and a copy whose digest differs from the Active skill's digest. It
  removes only that skill's folder with `os.RemoveAll`, never the own folder.
- A refused copy that differs keeps the entry and its detail says the copy differs; the refusal travels back in the
  next skills report, whose send is forced after a removal request.
- The Sync page shows **Remove copy…** on each failed entry that names an own folder, after a confirmation that
  names `~/.codex/skills/<name>` and the machine. The entry clears on the next poll once the machine says it is gone.

Checked.

- `TestRemoveOwnCopyRemovesAMatchingCopy`, `TestRemoveOwnCopyRefusesADifferingCopy`,
  `TestRemoveOwnCopyRefusesATraversalName` and `TestRemoveOwnCopyRefusesALink`.
- `TestRemoveOwnCopyIsAskedOfTheMachineOnce` drives the route and the poll.
- `go test ./internal/scan ./internal/api` and `npm run check` pass. The scan tests that held the old exact own-folder
  sentence were updated.

Not checked.

- The browser confirm-and-refresh path is not driven by a browser suite; it uses the existing `ConfirmDialog` and
  `act()` refresh. The machine's removal is tested at the function and route/poll level, not by running an enrolled
  agent against a real home folder.
- A copy that is a link is refused rather than unlinking it, which is stricter than the plan asked and keeps reet
  from touching a target it cannot see through the folder.
