## RECONCILE-OTHER-MACHINE-1: a reconcile can no longer rename an enrolled machine that only shares its hostname (5 December 2026)

Why. `reet scan --env NAME --reconcile` sends the OS hostname as `from` and NAME as `to` to `POST /api/v2/machines/merge`.
The first reconcile on machine A leaves an alias from its hostname (say `ubuntu`) to A. A second enrolled machine B with
the same hostname then sent `ubuntu` to `B`, the server resolved `ubuntu` to A through the alias and renamed A's
enrolment to B. Two machines that happened to share a hostname swapped identities without anyone asking.

What changed.

- `MergeMachinesFor` (`internal/store/store_machines.go`) returns the new `MergeRefused` error when `from` reached the
  source machine only through an alias, the destination is a different machine, and the source has an enrolment. Its text
  names the alias, the machine and the two ways forward (scan without `--reconcile`, or rename in Machines).
- The browser's rename sends the machine's own name as `from`, and the machine's own reconcile resolves to the same
  machine as its destination, so neither is refused. A source with no enrolment (a plain report) is still merged by alias.
- `mergeMachines` (`internal/api/sync.go`) answers 409 with that text, as a coded error (`merge_refused`). The only
  other caller is the MCP tool `reet_merge_machines`, which goes through the same route: `mcpDo` shows only a coded
  error's message, so without the code the person would have read a generic "HTTP 409; check resource IDs" line. The
  tool schema is unchanged. The scan prints the controller's text after "machine reconciliation failed".
- `docs/environment-sync.md` says a reconcile onto another enrolled machine's hostname is refused.

Checked.

- `TestReconcileThroughAnAliasCannotRenameAnEnrolledMachine` failed to build without the type and passes: the second
  machine's reconcile is refused and the enrolment keeps its name, the first machine's repeat and a rename by its own name
  succeed. `TestReconcileThroughAnAliasOfAnEnrolledMachineAnswers409` does the same over HTTP (409, 200, 200).

Not checked.

- Not tried with two real machines sharing a hostname.
- The MCP refusal text is not covered by its own test.
