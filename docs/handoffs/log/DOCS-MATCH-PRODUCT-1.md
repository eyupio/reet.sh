## DOCS-MATCH-PRODUCT-1: The public docs describe a library every machine follows, and four stage notes leave the site (5 December 2026)

**Why.** The audit (G-7, G-12, B-18, F-14, and the doc parts of A-16 and C-15) found public pages still describing sync plans to review, pins and receipts, a rescan step, snapshot writing and rollback as unimplemented, and Go 1.26. The product follows the library: Active skills go to every machine, Archived ones come off.

**What changed.**

- `mkdocs.yml`: `add-machine-in-context.md`, `browser-skill-import.md`, `machine-skill-import.md` and `machine-content-observations.md` are in `exclude_docs` and out of the nav. The files stay in the repository, as the other stage notes did. Links to them from `terminal-controller-commands.md`, `sync-skills-between-machines.md`, `quick-start.md`, `remote-agents-without-a-vpn.md`, `start-agent-session.md`, `docs/index.md` and the site footer (`overrides/partials/footer.html`) now go to a page that stays.
- `docs/index.md`, `quick-start.md`, `self-host-mcp-server.md`, `mcp.md`, `mcp/README.md`: no sync plan to review, no pins or receipts, Go 1.27, skill replies still carry `bookmarked` and `used` but `status` is the one to read.
- `docs/environment-sync.md`: empty machines connect from Add a machine, enrolled machines need no rescan, no target references. The session wording on the removal line is left to the sessions plan.
- `docs/setup-discovery.md`: backup writes an encrypted snapshot, remote list/test/delete/prune exist, rollback and verify exist. The restore paragraph says only what is not performed (dependency and version resolution, cross-OS translation), so it holds whether or not a merge choice exists.
- `docs/remote-agents-without-a-vpn.md`: `--allow-apply` lets reet install and remove skills so the machine follows the library.
- `docs/sync-skills-between-machines.md`: new paragraph on Import a machine skill. It lands Archived and becomes Active when you choose Restore on its row; Keep is the quick route.

**Checked.** The three greps in the task give no output. `mkdocs build --strict` and `scripts/check-docs.py` pass (76 pages). `mcp/test` does not read `mcp/README.md`. The plan missed two links to `add-machine-in-context` (the site footer and the machines panel on the home page); check-docs found them.
