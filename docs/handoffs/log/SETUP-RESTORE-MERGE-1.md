## SETUP-RESTORE-MERGE-1: `reet setup restore` can merge a saved setup into a file that already exists (5 December 2026)

Why. A restore onto a file that already existed could only skip it or replace it, and replace wrote only the saved
settings, so it removed everything else in that file (login details, other servers, counters). A fleet copy already
merged field by field; the command line did not.

What changed.

- `internal/setup/restore_apply.go`: `RestoreApplyOptions.Conflict` and `.Conflicts` accept `merge`. New
  `mergeConflict(file, destination)` reads the destination, parses it, keeps its settings as the base, and lays the
  saved settings and servers over it. The plan handed in is not changed: the merge works on copies of its actions and
  files. The merged file goes through the same rollback copy, journal, write and verify path as a fleet copy.
- An instruction, memory or skill file cannot be merged: with `merge` it is skipped, with the note `Skipped <path>:
  instruction and memory files cannot be merged; use --conflict <path>=replace to replace it.`
- A destination that does not parse is refused before anything is written: `cannot merge into "<path>": it is not valid
  <format>; fix the file, or choose skip or replace`.
- `internal/setup/cli.go`: `--on-conflict` and `--conflict PATH=` take `merge|skip|replace`; usage and help say so.
- `internal/setup/restore_wizard.go`: the conflict prompt offers merge (the default), skip, replace or cancel, and the
  warning says what merge and replace each do.
- `web/src/lib/SetupProfiles.svelte` and `docs/setup-discovery.md`: the wording matches.
- Tests: two new tests in `restore_apply_test.go` (merge keeps the destination's fields and servers; a broken
  destination is refused and left as it was); the two tests that used `merge` as an unknown policy use `overwrite`; the
  wizard test gains a `merge and verify` case.

Checked.

- The two new tests failed with `unknown conflict policy "merge"; use skip or replace` before the change and pass now.
- `go test ./internal/setup -count=1`, `go build ./...`, `go vet ./internal/setup`, `gofmt -l`.

Not checked.

- Not tried on a real machine with a real agent installed, or by resuming an interrupted merge journal by hand (the
  resume path re-derives the merge from the file as it now is, which gives the same content).
- A destination that changes between the merge and the write is caught by the existing digest check, but that is not
  covered by a new test.
- Merging into a `.jsonc` file rewrites it as plain JSON, as a fleet copy does; comments are not kept (Task 12 owns that).
