## GROUNDSKEEPER-TESTDATA-LINK-1: mend a dead link in the terminal-help fixtures README (16 December 2026)

Why. `internal/terminalhost/testdata/help/README.md` linked the Cline ACP probe note as `../../docs/research/...`, which
resolves to `internal/terminalhost/docs/research/...` and does not exist. The note is at `docs/research/cline-acp-probe.md`
in the repository root.

What changed. The link now climbs four levels. No code, fixture or test touched.

Not checked. `docs/research/skills-machines-sync-review-2026-11-05.md` also links source files that have since moved or
been renamed (`store_sync_library.go`, `SyncSetup.svelte` and others); that is a dated research note, so it was left alone.
