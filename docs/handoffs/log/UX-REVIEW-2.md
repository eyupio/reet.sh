## ID: Review Machines, Sync, Skills, Library and Backups in the staged UX review (3 Dec 2026)

Docs only. No product code, test or changelog fragment changes.

**What was reviewed.** Machines and a focused machine, adding a machine, the Commands, Settings and Import dialogs,
Sync, Skills, Library, and the user's Backups in Personal settings. Use case 1 from the machine side and use cases 5,
6 and 7 were walked. `UI_AUDIT.md` was reconciled id by id: C1-C5, H1-H3 and H5-H11, N1-N3 and N5-N8 are fixed;
H4 (Open terminal is still not the card's filled primary) and N4 (the overflow menu still lacks arrow-key roving)
remain open.

**Files.** `docs/design/ux-review/machines-sync-skills.md` (new), `docs/design/ux-review/patterns.md` (terms and
patterns appended, including three new vocabulary conflicts), eight cited screenshots under
`docs/design/ux-review/shots/`, and this handoff entry. This entry is the only change outside that folder.

**Method.** Read `PRODUCT.md`, `AGENTS.md` and `docs/ux-review.md`; loaded the `impeccable` skill in critique and
audit modes. Built the client at `3b2d1792` with `npm ci && npm run build` in `web/`, served it with
`vite preview --host 127.0.0.1 --port 4791 --strictPort`, and drove it with Playwright 1.64.1 using the existing
`web/tests/helpers/workspace.mjs` fixtures. Stopped the preview by its own PID. Screenshots were taken at
`deviceScaleFactor` 1.

**Coverage.** Every surface in this part appears in the coverage register as a finding or as reviewed with no
findings. Each page was seen at 1440 px and 390 px, in light and dark, with realistic data, empty or first-run data,
and a failed read where the page has one. No horizontal overflow and no uncaught page errors were seen. Touch
controls in `main` measured at least 44 px at 390 with a coarse pointer.

**Findings.** Ten: seven minor, three polish; no critical or major. The most useful are: the phone hides the
Active/Archive rule and the row action names on Skills (SKILL-02); the key warning on Backups offers "Check
destinations" (BACKUP-02); a failed Backups read has no retry (BACKUP-03); and "Compare & sync" survives on two
commands links (MACH-02). The rest are the Machines toolbar wrapping at 390 (MACH-01), a failed Sync read with no
retry and a heading that falls back to "Sync" (SYNC-01), a failed Skills read with no retry (SKILL-01), an
unavailable backup still claiming a next run (BACKUP-01), raw severity chips (BACKUP-04), raw revision dates in the
import dialog (MACH-03), and the "needs a look" / "Needs attention" split recorded in the vocabulary.

**Prior audits.** `UI_AUDIT.md` is settled above. `docs/ux-review.md` findings 1-5 remain present; finding 6 is now
moot because the old sync controls were removed; findings 7-8 remain deliberate; finding 9 (Skills and Library both
list skills) remains open as a product question. `docs/desk-terminal-ux-audit.md` W-001 to W-004 and W-006 to W-010
and Q-1 to Q-6 remain open, W-005 is partly implemented (match counting, no regex), and the Home fidelity audit's F1
and F4 remain open; they belong to other parts, so they are referenced, not restated.

**Not checked.** The other eight areas. No real controller, machine or backup destination was contacted: the API was
stubbed, so live enrolment timing, real machine traffic and real off-site uploads were not exercised. Screen-reader
output was not tested with a screen reader; accessible names were read from the DOM. Motion and reduced motion were
not reviewed beyond the static layouts. The Import a machine skill dialog's request and approval steps were read from
source; its source, save-to and private-copy history states were seen in the fixture runs.
