## ID: Review the staged UX review and close its evidence gaps (3 Dec 2026, re-checked after delivery review)

Docs only. No product code, test or changelog fragment changes.

**What was done.** This is the review stage of the staged UX review. It checked the four parts against the seven
delivery-review criteria: scope, page coverage, use-case walks, finding fields, the README's top ten, vocabulary and
index, prior-audit reconciliation, and the light/dark at 390 and 1440 claim. After the delivery review of `ebd0681e`
sent the stage back, the same checks were repeated against a fresh build and the gaps below were closed.

**What was fixed.**

- The README and the three part reports said `docs/ux-review.md` findings 1, 2 and 4 were still present. They are
  fixed on the current tree: the dead components are gone, Account → Sign-ins is the label, and Setups is the name.
  Those rows now say **Fixed**; finding 3 (Sync name) is **Partly fixed** because MACH-02 remains; finding 5 is
  **Partly fixed** because ADM-01, MACH-03 and ACT-01 remain; finding 6 is **Fixed (moot)**; findings 7 and 8 are
  marked as kept by decision; finding 9 stays **Still open**.
- The coverage register now names the supporting pages the three parts did not list: Prompts, Setups, Lists
  (including a shared list and a public link), Usage and Cline usage, Skill insights, Teams & organisations, Support
  and a support ticket, and MCP access consent. These were swept in this stage, and the existing `lists`, `setups`,
  `spaces`, `usage`, `inbox` and `skill-buddy` suites exercised their populated states.
- UNI-01 now cites the eight source lines behind its eight failure variants directly, not only through the page
  findings. The README has a **Delivery check** table that maps all seven criteria to their evidence.

**Files.** `docs/design/ux-review/README.md`, `docs/design/ux-review/entry-home-sessions.md`,
`docs/design/ux-review/machines-sync-skills.md`, `docs/design/ux-review/factory-gaffer-admin.md`,
`docs/design/ux-review/uniformity.md` and this handoff entry. This entry and the earlier parts' entries are the only
changes outside `docs/design/ux-review/`.

**How the seven criteria are met.**

1. **Scope.** `git diff --name-only` from the staged review's base lists only `docs/design/ux-review/` and the
   `docs/handoffs/log/UX-REVIEW-*` entries. No product, test or changelog file is in the review's own diff.
2. **Page coverage.** Every surface in scope is in the README's coverage register with a finding id or "Reviewed, no
   findings". The supporting-page rows added here close the gap against the route table in `web/src/App.svelte` and
   the older inventory in `docs/ux-review.md`.
3. **Use cases.** Each of the nine has a walk-through with a **Steps** count and a **Where it breaks** paragraph:
   1-3 in `entry-home-sessions.md`, 5-7 in `machines-sync-skills.md`, 4, 8 and 9 in `factory-gaffer-admin.md`, and all
   nine again across the hand-offs in `uniformity.md`.
4. **Finding fields.** All 35 records carry severity, size, page, evidence with `file:line`, a fix brief and a
   screenshot where the finding is visual; a script parsed the 35 headings and found no missing field.
5. **README.** It holds the top ten, the vocabulary table (one term to keep per concept) and an index of all 35
   findings; the index ids, severities and sizes match the finding records.
6. **Prior audits.** `docs/ux-review.md`, `UI_AUDIT.md`, `docs/desk-terminal-ux-audit.md` and
   `docs/design/agents-home/fidelity-audit-1.md` are settled id by id as fixed, still open, partly fixed or
   superseded. No earlier item is re-reported as a new finding.
7. **Browser matrix.** Each part's **Matrix walked** table records 1440 and 390 in light and dark. This stage rebuilt
   the client (`cd web && npm run build`), served it with `npx vite preview --host 127.0.0.1 --port 4931 --strictPort`,
   and re-swept 42 routed pages at those four cells (168 renders) plus the supporting pages. No page overflowed its
   viewport and no page raised an uncaught error. The preview was stopped by its own PID. The supporting-page sweep's
   only non-result was the support-ticket page on an unmocked failed read; `inbox.e2e.mjs` then exercised that page
   with its own fixture and passed.

**Checked.** Internal links and anchors: 0 broken. `shots/`: 31 files, all cited, and every cited shot exists. Finding
records: 35, each with the six fields. README index and top ten: match the 35 records (24 minor, 11 polish, no
critical or major). Use cases: 9, each with steps and a break. Browser runs: the review-stage sweep above, plus
`lists.e2e.mjs`, `setups.e2e.mjs`, `spaces.e2e.mjs`, `usage.e2e.mjs` and `inbox.e2e.mjs` against the same built UI,
all passing.

**Decisions left.** The vocabulary table is repeated verbatim in `README.md` and `uniformity.md` (8 KB each). It is
consistent today but is two sources of truth; a later pass could keep the table in the README and have
`uniformity.md` link to it. This stage does not change it, because the handover deliberately puts the settled table in
both. The five handoff entries (`UX-REVIEW-1` to `5`) remain as the record of each part and this review.

**Not checked.** No live controller, machine, provider, mail server, off-site backup destination or identity provider
was contacted: the API was stubbed, so real planning, stage sessions, mail sends, backup runs, SSO linking and a
controller move were not exercised. Use case 4's plan, delivery-review and merge internals were read from source and
the existing suites, not driven. Screen-reader output and motion beyond the static layouts were not re-tested here.
