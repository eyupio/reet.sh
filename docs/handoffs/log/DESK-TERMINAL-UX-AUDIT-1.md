## DESK-TERMINAL-UX-AUDIT-1: the desk terminal audit records its evidence, gaps and work-off plan (30 November 2026)

The design stage asked for an audit of reet's desk and session terminal against a set of peer terminals. `AGENTS.md`
forbids naming products reet was compared with in a doc, and the design left the naming decision open. This entry uses
the role-label option: the audit names each peer by role only, and the source list with links and access dates stays in
the design record outside the repository.

What changed.

- `docs/desk-terminal-ux-audit.md`: the audit, with the seven agreed sections: scope and method, capability inventory,
  feature matrix, gap summary, P0/P1/P2 work-off plan, independent streams, and product decisions. The inventory has 36
  capability records with code references. The gap summary has ten gaps, no P0, four P1 and six P2; every gap names a
  work item with Given/When/Then criteria and a runnable check. The stream manifest gives every work item an exclusive
  file list, including tests, and sequences the items that share `TerminalPane.svelte`, the terminal protocol or the
  appearance files.
- `internal/desk/audit_doc_test.go`: checks the seven sections are present and in order, every anchor resolves, the
  capability and gap IDs are contiguous, the matrix values are from the agreed set, every gap and work item trace to
  each other, each code reference exists and contains its symbol, the role labels are present, and the audit stays out
  of the public docs build.
- `mkdocs.yml`: adds the audit to `exclude_docs`, as the design and research notes already are, so `--strict` does not
  ask for a nav entry on a page that is not public.

Checked: `go test ./internal/desk -count=1`; `.venv-docs/bin/mkdocs build --strict`; and
`.venv-docs/bin/python scripts/check-docs.py` (77 pages, all local links, anchors, assets, metadata, schema, search,
sitemap and crawler files passed).

Not checked, and known limits.

- No peer product was installed, run or measured. Peer cells are limited to what official documentation said when read
  on 30 November 2026, and stay `Not verified` where that documentation did not settle the point. The absence of a
  search hit was never treated as absence in a peer.
- This stage changed no application code and implemented no work item. The plans describe intended behaviour and
  verification; they are not evidence that a work item exists.
- A real shell, a real machine and a browser were not exercised because the only runtime change is the docs exclusion.
- The naming decision is still the maintainer's. If they choose a named comparison, the role labels, the source note and
  the URL check in `audit_doc_test.go` need a follow-up change.
