## OWN-COPY-COMPARE-1: compare and resolve a differing own-folder copy (18 December 2026)

Why. Sync kept refusing to remove a copy in an agent's own skills folder when its digest differed from the library's,
and the page had no way to compare it, keep local work, or remove it anyway.

What changed.

- Compare asks the machine for the copy's files over the existing request/poll path. A connector advertises
  `X-Reet-Own-Copy-Actions: 1`; only then does the controller hand over read requests and forced removals, while
  `X-Reet-Remove-Copies` and ordinary removals are unchanged. The machine reads only inside the named own folder,
  refuses links, traversal names and names that are not one plain path element, and caps a copy at 2 MB.
- The controller stores the upload, renders a file-by-file diff (text diffs; `binary file differs` otherwise) and the
  page shows it as text in a preformatted block, never as HTML.
- Remove anyway queues a forced removal through the same local allow-apply, lock and foreign-home gates, without the
  digest check but with the same path checks. Use this copy as the library's skill asks for confirmation, then saves
  the uploaded files as a library revision so the next desired state matches the copy.
- A dismissal stores the copy digest and hides the entry only while the machine still reports that digest; a changed
  copy returns. Undo shows it again. Own-folder failures now carry their digest and reason `differs`.

Checked.

- `go test ./internal/scan ./internal/api ./internal/store` and the web sync tests plus `svelte-check`.
- New tests cover the 2 MB cap, links/traversal, force removal, read upload, text/binary diffs, dismissal and digest
  change (including a stale managed copy still showing after dismissal), and Use as library making the desired skill match
  the copy. Copies of one skill in two own folders are keyed apart in the page.

Not checked.

- No browser suite drives the compare dialog or the inline confirmation; the component logic and page source are
  checked by the sync unit test and `svelte-check`.
