## ID: Review the staged UX review and close its evidence gaps (3 Dec 2026)

Docs only. No product code, test or changelog fragment changes.

**What was done.** This is the review stage of the staged UX review. It checked the four parts against their acceptance
criteria: scope, page coverage, use-case walks, finding fields, the README's top ten, vocabulary and index, prior-audit
reconciliation, and the light/dark at 390 and 1440 claim.

**What was fixed.** BACKUP-04 is a visual finding but its evidence cited source only; it now cites
`shots/backups-attention-dark-1440-default.png`. The prior-audit section wrongly said `fidelity-audit-1.md` rows
X1-X3, F5, F7-F10 and S1-S6 were "owned by the cross-page part", which never named them. Those rows are now settled
against the current source: X1, X2 and S1-S6 fixed, X3 partly fixed, F1, F4, F5, F9 and F10 still open, and F7-F8
superseded by the rebuilt fleet strip. The README and the entry report say the same thing.

**Files.** `docs/design/ux-review/README.md`, `docs/design/ux-review/entry-home-sessions.md`,
`docs/design/ux-review/machines-sync-skills.md` and this handoff entry.

**Checked.** Every internal link and anchor resolves; every `shots/` file is cited and every cited shot exists; all 35
findings carry severity, size, page, evidence, fix and a shot where visual; the README index matches the 35 finding
records (24 minor, 11 polish, no critical or major); the three parts' matrices state 1440 and 390 in light and dark;
the nine use cases each have a step count and a "where it breaks".

**Decisions left.** The vocabulary table is repeated verbatim in `README.md` and `uniformity.md` (8 KB each). It is
consistent today but is two sources of truth; a later pass could keep the table in the README and have
`uniformity.md` link to it. This stage does not change it, because the handover deliberately puts the settled table in
both. The four handoff entries (`UX-REVIEW-1` to `4`) remain as the record of each part.

**Not checked.** This stage did not rebuild or re-drive the UI. It verified the prior-audit rows from source and the
existing shots, so the browser matrix and live hand-off claims are the earlier parts' evidence, not re-taken here.
