## ID: Review Factory, Gaffer, Activity, Notifications, Account, Admin, Hosting and Community in the staged UX review (3 Dec 2026)

Docs only. No product code, test or changelog fragment changes.

**What was reviewed.** Factory and Pathways, Gaffer (launcher, chat, settings, crew and outcome dialogs), Activity,
Notifications, every Account section, all thirteen Admin tabs, Write a skill, Community and the not-found page. Use
cases 4, 8 and 9 were walked. `docs/ux-review.md` was reconciled: findings 1-5 remain, finding 5's date-format fix
did not reach Admin (ADM-01), 6 is moot, 7-8 remain deliberate, and 9 remains open. `UI_AUDIT.md` is Machines and was
settled by the earlier part; its H4 and N4 remain open there.

**Files.** `docs/design/ux-review/factory-gaffer-admin.md` (new), `docs/design/ux-review/patterns.md` (terms and
patterns appended, including nine new vocabulary conflicts), eleven cited screenshots under
`docs/design/ux-review/shots/`, and this handoff entry. This entry is the only change outside that folder.

**Method.** Read `PRODUCT.md`, `AGENTS.md`, `UI_AUDIT.md`, `docs/ux-review.md` and both earlier reports in this folder;
loaded the `impeccable` skill in critique and audit modes. Built the client at `6ab07e20` with `npm ci && npm run
build` in `web/`, served it with `vite preview --host 127.0.0.1 --port 4812 --strictPort`, and drove it with Playwright
1.65.0 using the existing `web/tests/helpers/workspace.mjs` fixtures. Stopped the preview by its own PID.
Screenshots were taken at `deviceScaleFactor` 1.

**Coverage.** Every surface in this part appears in the coverage register as a finding or as reviewed with no
findings. Each page was seen at 1440 px and 390 px, in light and dark, with realistic data; empty or first-run data
was seen where it was forced. A failed read was seen on each page family (Factory, Activity, Notifications, Account
Profile, Admin Overview, Write a skill and Community); the individual Admin tabs share the same status read. The full
matrix run found no horizontal overflow and no uncaught page errors.

**Findings.** Nine: six minor, three polish; no critical or major. The most useful are: Admin → Users puts the whole
single sign-on form above the people list (ADM-04); a failed Write a skill read shows the username-claim form and no
retry (HOST-01); a failed Account Profile read leaves an editable form of fallback values with Save enabled
(ACCT-01); a failed Admin read is one raw line and no retry (ADM-02); and a failed notification read makes the
preferences panel claim there are no notification kinds (NOTIF-01). The rest are Admin timestamps that ignore the
account format (ADM-01), a kept Activity run with a fixed British date (ACT-01), "1 install locations" and "1
reports" on Admin Environments (ADM-03), and em dashes in select options on Account and Admin (COPY-01).

**Prior audits.** `UI_AUDIT.md` is settled elsewhere and H4/N4 stay open. `docs/ux-review.md` findings are recorded
above. The earlier part's BACKUP-01 to BACKUP-04 still appear on Admin → Backups because it reuses the same
component; they are referenced, not counted again. `docs/desk-terminal-ux-audit.md` W-001 to W-004 and W-006 to W-010
and Q-1 to Q-6 remain open, W-005 is partly implemented (match counting, no regex), and the Home fidelity audit's F1
and F4 remain open; they belong to other parts.

**Not checked.** The other eight areas. No live controller, machine, provider, mail server or backup destination was
contacted: the API was stubbed, so real Gaffer planning, real stage sessions and real mail or backup runs were not
exercised. Screen-reader output was not tested with a screen reader; accessible names were read from the DOM. Motion
and reduced motion were not reviewed beyond the static layouts. The Factory plan, delivery-review and merge steps
and the Gaffer outcome dialog's provider failure were read from source and the existing suites; the dialogs' populated
and empty shells were seen in the fixture runs.
