# Machines, Sync, Skills, Library and Backups: UX review

Date: 3 December 2026. Baseline: `3b2d1792` (the entry, Home, Sessions and Desks part).
This is the Machines, Sync, Skills, Library and Backups part of the staged UX review. It changes no product code
and adds no changelog fragment. The other areas are reviewed in their own parts.

## What this part covers

- Machines (`/machines`): the fleet, a focused machine (`?machine=`), the empty and error states, and the toolbar.
- Adding a machine: the Add a machine dialog (`#add-machine`), its status watch and its step-by-step alternative.
- The dialogs reached from a machine card: Commands, Settings, and Import a machine skill.
- Sync (`/sync`): one row per machine, the Sync on / Paused switch, Retry, the connector update, Recent activity.
- Skills (`/skills`): the list, the add field, Active and Archived, row actions, filters and Library tools.
- Library (`/library`): every owned item, the status filter and the per-item status control.
- Backups (`/account/backups`): the user's backups in Personal settings, overview, copies, destinations, schedule and
  runs.

Out of scope, and left to their own parts: the signed-out entry pages, Home, Sessions and Desks, Factory, Gaffer,
Account and Admin beyond the Backups section, Hosting, cross-page shell uniformity and overdrive. Where a shell
finding from the earlier part is met again (the Gaffer launcher over content, the load-error frame) it is named by
its existing id and not restated.

## Method

- Read `PRODUCT.md` as the brief and `AGENTS.md` for house style; loaded the `impeccable` skill in critique and audit
  modes. Read `UI_AUDIT.md` and `docs/ux-review.md` before looking at the current UI.
- Built the client at `3b2d1792` with `cd web && npm ci && npm run build`, served it with
  `npx vite preview --host 127.0.0.1 --port 4791 --strictPort`, and stopped that PID when the review ended.
- Drove the built UI with Playwright 1.64.1 and the existing `web/tests/helpers/workspace.mjs` fixture API, with
  fixture shapes copied from `machines-fleet.e2e.mjs`, `sync-page.e2e.mjs`, `library.e2e.mjs`, `first-skills.e2e.mjs`
  and `admin-backups.e2e.mjs`. No product code or test was changed.
- Each page was seen at 1440 px and 390 px, in light and dark, with realistic data, first-run or empty data, and a
  forced failed read. 390 px runs used a coarse pointer (`hasTouch`).
- Screenshots under `shots/` are kept only where a finding cites one. They were taken at `deviceScaleFactor` 1 and
  named `<area>-<page>-<theme>-<width>-<state>.png`.

### Matrix walked

| Surface | 1440 light | 1440 dark | 390 light | 390 dark | Empty or first run | Failed read | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Machines (fleet) | yes | yes | yes | yes | no machines | yes | Three machines: one installing, one paused with an update waiting, one in sync |
| Machines (focused) | yes | yes | yes | yes | n/a | n/a | `?machine=thinkpad`; one card, breadcrumb, no global count |
| Add a machine | yes | yes | yes | yes | name empty | n/a | Name entered also seen, with the check-again footer action |
| Machine Commands | yes | yes | yes | yes | n/a | n/a | Rescan, Live agent and Upgrade tabs |
| Machine Settings | yes | yes | yes | yes | n/a | n/a | Updates, Sync, Inventory, Access |
| Import a machine skill | yes | yes | yes | yes | empty private copies | n/a | Source, save-to and private copy history seen with a fixture |
| Sync | yes | yes | yes | yes | no machines | yes | Failed, offline, paused and needs-update machines |
| Skills | yes | yes | yes | yes | no skills | yes | Active with installing, failed and archived rows |
| Library | yes | yes | yes | yes | empty library | yes | Five items across Active and Archived |
| Backups | yes | yes | yes | yes | missing key | yes | Overview, Copies, Destinations, Schedule, Runs tabs |

No page overflowed its viewport (`document.documentElement.scrollWidth <= innerWidth`) in any cell above. No page
raised an uncaught error in the fixture runs. Touch targets were measured at 390 with a coarse pointer: every
control in `main` measured at least 44 px, except inline text links that grow to 44 px on coarse pointers.

## Use cases walked

The nine use cases are shared across the staged review. This part owns use case 1 from the machine side, and use
cases 5, 6 and 7.

### Use case 1, from the machine side: connect the first machine

Steps: 7. Waits: 2 (the machine enrolling, and its first scan).

1. Finish owner setup and land on Home; Home offers Add a machine, which goes to Machines.
2. On Machines, choose Add a machine. The dialog opens on step 1, Name it.
3. Type the machine name. The commands appear in step 2, Run it.
4. Run the command on the machine and make an enrolment code in step 3.
5. Wait while the status moves from "Waiting for it" to "Connected" and the first scan lands.
6. Choose "Done, show studio". The dialog closes and the new card is marked "Just added".
7. Read the card: inventory current, skills in sync, open terminal or start an agent.

Dead ends: none. Where it breaks: the phone toolbar that starts this journey wraps into an uneven stack
(MACH-01), but the primary Add a machine is still the first and only filled action. A machine that never reports
leaves the dialog on "Waiting for it", with "I've run it, check again" and the step-by-step link still available;
that is honest, not a dead end.

### Use case 5: keep every machine following the library

Steps: 7. Waits: 2 (the first Sync read, and the poll after an action).

1. Open Sync from the Machines subnav, or from the "machines need a look" chip on Skills.
2. The heading is one sentence for the fleet ("1 machine needs a look."), with a lede that states the one rule.
3. Read one row per machine: in sync, failed, offline, paused, or needs a newer reet.
4. On the failed machine, read what failed and press Retry.
5. Use the Sync on switch to pause a machine, then resume it.
6. On a connector behind the protocol, press Update reet.
7. Check Recent activity for what the machines did.

Dead ends: none while the read succeeds. Where it breaks: when the first read fails, the page is a heading and one
error line with no Retry (SYNC-01). The page also calls the same state "needs a look" here and "Needs attention" in
the fleet filter and Backups (see the [uniformity decisions](uniformity.md#where-the-same-job-is-solved-differently) and the [vocabulary](README.md#vocabulary)).

### Use case 6: add a skill and manage what the machines keep

Steps: 8. Waits: 2 (the skill read, and the machines installing or removing).

1. Open Skills.
2. Paste a skills.sh link or an npx command into Add a skill.
3. Choose Add. The skill becomes Active.
4. Follow the sync chip, or open Sync, to see where it lands.
5. Archive a skill to take it off the machines; Undo is offered in the toast.
6. Delete a skill; the confirmation names what is lost when it was written here or has no copy.
7. Open Library to see every owned item and change its status with the select.
8. Use Write a skill (Hosting) when the skill starts in reet.

Dead ends: none. Where it breaks: on a phone the one sentence that explains Active and Archive is hidden, and the
row actions become unnamed icons for sighted users (SKILL-02). A failed first read leaves an empty panel and no
Retry (SKILL-01). Skills and Library both set the same Active/Archived status; the older review's finding 9 records
that overlap as a product question and it is still open.

### Use case 7: protect and recover the library

Steps: 8. Waits: 2 (the backup status read, and the copy being taken).

1. Open Personal settings and choose Backups.
2. Read the backup status, the policy and any findings.
3. Choose Back up your library now.
4. Add an off-site destination, Test it, then Save it.
5. Verify a copy.
6. Restore a copy from the Copies list (a user restore), or run the printed command for an instance restore.
7. Apply retention, or copy existing copies off-site.
8. Download or delete a copy.

Dead ends: none while the read succeeds. Where it breaks: when backups are unavailable, the page still shows a
next run and a policy as if they were operating (BACKUP-01); the key warning's only action says "Check
destinations" (BACKUP-02); and a failed first read has no Retry (BACKUP-03).

## Findings

Severity is one of critical, major, minor, polish, overdrive. Size is S, M or L.

### MACH-01: the Machines toolbar wraps into an uneven three-action stack at 390

- Severity: polish. Size: S.
- Page: Machines, 390 px, populated and focused.
- Use case hurt: 1, the first action a new owner takes on a phone.
- Problem: Add a machine and Import a machine skill… share the first row; Refresh status is alone on a full-width
  second row, centred, with the refresh status line under it. The three actions read as two different toolbars
  rather than one set, and the lone full-width Refresh looks more important than the import beside it.
- Evidence: `web/src/lib/EnvironmentSync.svelte:342-346` (`.page-tools .btn { flex: 1 1 auto }` at
  `max-width: 560px`); shot `shots/machines-toolbar-light-390-default.png`.
- Fix brief: let the three actions share rows without a lone stretched button: keep Add a machine primary and put
  Import and Refresh together as quiet actions, or move Import into the card overflow where it already belongs.
  Check the toolbar at 320, 390 and 414 with one and with many machines.

### MACH-02: "Compare & sync" survives on the two commands links

- Severity: minor. Size: S.
- Page: Machine Commands dialog and the step-by-step setup, reaching Sync.
- Use case hurt: 5, learning the one name for the fleet's sync view.
- Problem: `docs/ux-review.md` finding 3 unified the page on **Sync**, but the Commands dialog's primary still says
  "Open compare & sync" and the step-by-step wizard says "Open compare & sync for {host}". Both also point at the
  legacy `?view=compare` address rather than `/sync`.
- Evidence: `web/src/lib/MachineCommands.svelte:94`, `web/src/lib/MachineSetup.svelte:510`,
  `web/src/lib/machineSetup.ts:80`; shot `shots/machines-commands-light-1440-default.png`.
- Fix brief: label both **Open Sync** (or **Open Sync for {host}**) and send them to `/sync`, keeping any legacy
  redirect for old links. Check that no visible "compare" remains under Machines, Sync or a card dialog.

### MACH-03: private copy revision dates ignore the account date format

- Severity: polish. Size: S.
- Page: Import a machine skill, Private copies revision history.
- Use case hurt: 6, reading when a private copy changed.
- Problem: the revision list formats `createdAt` with bare `toLocaleString()`, so it ignores the date order and
  time zone chosen in Account → Profile. The rest of this part shows a relative label (`agoLabel`, `ago`) or uses
  `formatWhen`; this list prints a full locale date and time.
- Evidence: `web/src/lib/MachineSkillImports.svelte:117`; shot `shots/machines-import-light-390-default.png`.
- Fix brief: pass `timeZone` and `dateFormat` into the import dialog and use `formatWhen`, as the rest of this part
  does. Check a dmy, mdy and ymd account against the same revision, in both themes.

### SYNC-01: a failed Sync read has no retry

- Severity: minor. Size: S.
- Page: Sync, first read fails.
- Use case hurt: 5, learning where a machine stands when the controller is already unhappy.
- Problem: the page falls back to the heading "Sync" and one line, "Couldn't read your machines: …". There is no
  Retry and no link back to Machines; the page only tries again on its 15-second poll. Every other first-read
  failure in this part except Skills and Backups offers a retry.
- Evidence: `web/src/lib/sync/SyncPage.svelte:147-148`; shot `shots/sync-error-light-390-error.png`.
- Fix brief: put the failure inside the normal page frame, name it ("Sync could not read your machines"), and add a
  **Try again** button that calls `read()` beside **Back to Machines**. Check 1440 and 390, light and dark.

### SKILL-01: a failed Skills read leaves an empty panel with no retry

- Severity: minor. Size: S.
- Page: Skills, first read fails.
- Use case hurt: 6, managing skills when the library read fails.
- Problem: the error is a single red line under the add field. The Active/Archived tabs lose their counts and the
  panel below is blank, with no skeleton, no sentence and no Retry. A person cannot tell a failed read from an
  empty library except by the red line, and must wait for the poll or reload.
- Evidence: `web/src/lib/skills/SkillsPage.svelte:604,666`; shot `shots/skills-error-light-390-error.png`.
- Fix brief: show the error in the panel area with a **Try again** that performs the tab read, and keep the last
  successful rows if there are any. Check the failed read on both tabs and at both widths.

### SKILL-02: a phone hides the Active/Archive rule and the action names

- Severity: minor. Size: S.
- Page: Skills, 390 px.
- Use case hurt: 6, understanding what Active and Archive do on a phone.
- Problem: below 560 px the lede is `display: none`, so the only sentence that explains "Active goes on every
  machine, Archive takes it off" disappears. At the same time each row's Archive and Delete become icon-only
  (their labels are visually hidden), and the description and source are hidden too. A sighted phone user is left
  with two unlabelled icons and no rule connecting them to the machines.
- Evidence: `web/src/lib/skills/SkillsPage.svelte:806`, `web/src/lib/skills/SkillRow.svelte:175`; shot
  `shots/skills-phone-light-390-default.png`.
- Fix brief: keep one compact line of the rule on a phone (for example "Active is on every machine"), and keep a
  visible word on at least the primary row action. Check 320, 390 and 414, with no machines, one machine and many.

### BACKUP-01: an unavailable backup still claims a next run

- Severity: minor. Size: S.
- Page: Backups, overview, when the backup key is missing or unusable.
- Use case hurt: 7, trusting the schedule.
- Problem: the banner says "Nothing is being backed up" and the status card says "Backups are unavailable", but the
  subtitle still says "This machine and off-site · Every 1d" and the policy still lists a future **Next run**.
  Two parts of the page disagree about whether anything will run.
- Evidence: `web/src/lib/Backups.svelte:537,604`; shot `shots/backups-empty-light-390-empty.png`.
- Fix brief: when `status.enabled` is false, say "No copies will run until the key is fixed" in place of the next
  run, and drop the schedule claim from the status subtitle. Check the missing-key state at both widths and themes.

### BACKUP-02: the key warning offers "Check destinations"

- Severity: minor. Size: S.
- Page: Backups, overview, Needs attention.
- Use case hurt: 7, fixing the thing that is actually wrong.
- Problem: the findings block always puts one **Check destinations** button in its header. On the fixture warning
  ("The backup key is stored on the same disk as the backups.") the destinations are healthy; the action sends the
  person to the wrong section and no action addresses the key.
- Evidence: `web/src/lib/Backups.svelte:588-591`; shot `shots/backups-attention-dark-1440-default.png`.
- Fix brief: choose the action from the finding code: a key warning opens the recovery guidance (or names the key
  path), an upload error opens Destinations, and a last-run error opens Runs. Keep **Check destinations** only when
  the finding is about a destination. Check a key warning, an unreachable destination and a failed last run.

### BACKUP-03: a failed Backups read is a dead end

- Severity: minor. Size: S.
- Page: Backups, first read fails.
- Use case hurt: 7, checking protection when the controller is already in doubt.
- Problem: "The backups could not be read" is the whole page. Unlike Library, there is no Try again, and unlike
  Machines there is no refresh action in the section; the page does not poll. The only recovery is a reload.
- Evidence: `web/src/lib/Backups.svelte:519-521`; shot `shots/backups-error-light-1440-error.png`.
- Fix brief: render the failure in the Backups frame with a **Try again** that calls `load()` and a link back to the
  account overview. Check 1440 and 390, light and dark.

### BACKUP-04: findings print raw lower-case severities

- Severity: polish. Size: S.
- Page: Backups, overview, Needs attention.
- Use case hurt: 7, scanning what is wrong.
- Problem: each finding starts with a bordered chip reading `warning` or `error` in lower case. The product's own
  marks (`!`, `✕`, `✓`) carry severity elsewhere, and a lower-case machine word reads like a log line beside the
  sentence that follows.
- Evidence: `web/src/lib/Backups.svelte:591-594`; shot `shots/backups-attention-dark-1440-default.png`.
- Fix brief: use the product mark for the severity (with a screen-reader label) or capitalise the word and treat it
  as a state chip. Keep the sentence as the finding's voice. Check a warning, an error and an info row.

## Prior audits, rechecked

### `UI_AUDIT.md` (Machines)

Every original id is settled below as still open or fixed. Measurements were taken on the current build at 1440 and
390 with the same fixture shapes as the original audit.

| Id | Status in this pass |
| --- | --- |
| C1 (two onboarding systems) | **Fixed.** `TerminalReadiness` is gone; `MachineSetup` is the only numbered flow and it sits behind a collapsed "Set up a machine by hand" disclosure. |
| C2 (three connect CTAs) | **Fixed.** Add a machine is the one primary and opens `AddMachineDialog`; "Connect a machine" remains only for a writer in legacy token mode, where the dialog is not offered. |
| C3 (unstyled toolbar button) | **Fixed.** The button is `class="btn quiet"` and reads "Import a machine skill…". |
| C4 (machines below the fold) | **Fixed.** First card top is 384 px at 1440 and 560 px at 390 (targets 500 and 650). The Projects rail is a collapsed drawer and the setup card is below the grid. |
| C5 (status colour contradicts text) | **Fixed.** The card dot is derived from `agentTone`: green online, `--warn` paused, outlined offline. |
| H1 (mobile nav wraps) | **Fixed.** The section nav becomes one compact selector at phone width. |
| H2 (long names break mid-word) | **Fixed.** The card title is clamped to two lines and keeps the full name in `title`. |
| H3 (destructive 11.8 px links) | **Fixed.** Revoke and both Forget actions live in Settings → Access; the agent list keeps only Copy rescan command. |
| H4 (every card action has equal weight) | **Still open.** Commands and Settings moved into the overflow, but Open terminal and Start an agent are still the same outlined weight and no card action is the filled primary. `web/src/lib/MachineFleet.svelte:392-393`. |
| H5 ("Everything in sync" still offers Sync now) | **Fixed.** The old per-card Sync now is gone; a synced card shows "Skills in sync" and no primary control. |
| H6 (readiness card permanent) | **Fixed.** The readiness checklist is gone from the page. |
| H7 ("Try again…" has no object) | **Fixed.** A failed update is labelled "Retry update to {version}". `web/src/lib/AgentUpdate.svelte:60`. |
| H8 (focused mode mixes counts) | **Fixed.** The H1 is the host with a Machines eyebrow, the breadcrumb sits above the card, and the global fleet count and setup card receive only the focused machine. |
| H9 (no loading state) | **Fixed.** The fleet renders a labelled skeleton while the first read is under way. |
| H10 (inconsistent icon language) | **Fixed.** The arrow, x, refresh and more controls use `Icon`; no glyph family remains in these components. |
| H11 (dialog footer has no action) | **Fixed.** The footer keeps a stable layout with "I've run it, check again" while waiting and "Done, show {host}" when ready. |
| N1 (three date formats) | **Fixed.** Cards use `agoLabel` for recency and `formatWhen` for the absolute title, with the account's time zone and format. |
| N2 (near-homonym private skills) | **Fixed.** The import flow is "Import a machine skill…" and its content is "Private copies"; the per-scope "Private skills" entry is gone. |
| N3 (duplicate Sessions entry) | **Fixed.** The page subnav is Inventory & connection and Sync only. |
| N4 ("…" menu keyboard incomplete) | **Still open (reduced).** Escape, outside-click and a card context menu were added, but the `role="menu"` still has no arrow-key roving. `web/src/lib/MachineFleet.svelte:395-402`. |
| N5 (Advanced duplicates destructive paths) | **Fixed.** Whole-machine Remove and per-scope Forget are in Settings → Access; Advanced keeps merge/rename and server-only reports. |
| N6 (no sort or filter) | **Fixed.** The fleet sorts by attention then host, has a search over host/alias/skill, and shows a status filter above six machines. |
| N7 (Commands dialog competing exits) | **Fixed.** One footer primary and the header close; "Set up from scratch" is gone, and the footer link is MACH-02's stale label. |
| N8 (`aria-current` misuse) | **Fixed.** No `aria-current` remains on the machine article. |

The "Status, 2 November 2026" note at the foot of `UI_AUDIT.md` listed N1, N7, N8 and H10 as open; all four are now
fixed. H3 and N6, listed there as fixed and partly fixed, remain fixed.

### `docs/ux-review.md`

- Findings 1, 2 and 4 (dead components, Sign-ins, Setups name) are fixed on the current tree. MACH-02 shows that
  finding 3 did not reach the two commands links; MACH-03 continues finding 5 (date formats) into the private-copy
  history.
- Finding 6 (several Sync entry points) is fixed because it is moot: the old sync controls, `FleetActions`,
  `SyncControl` and `SyncSetup`, are gone, and no "Sync all machines" control remains.
- Finding 7 (bell and Home waiting list) and finding 8 (Home fleet cards) remain deliberate duplicate state.
- Finding 9 (Skills and Library both list skills) remains open as a product question. Library was reviewed with no
  new finding; its lede does explain that Active is what every machine keeps.

### Older terminal and Home audits

- `docs/desk-terminal-ux-audit.md`: W-001 to W-004 and W-006 to W-010 and Q-1 to Q-6 remain open, and W-005 is partly
  implemented (match counting, no regex); they are owned by the Sessions and Desks part. No terminal surface is
  re-reported here.
- `docs/design/agents-home/fidelity-audit-1.md`: F1 and F4 remain open and are owned by the cross-page uniformity
  part. Home itself is not re-reviewed here.

## Overdrive ideas, not recommended for this pass

| Idea | Why it would help | Cost |
| --- | --- | --- |
| One "needs attention" section across Machines, Sync and Backups | Makes the same state read the same everywhere | S once MACH-02 and the term conflict are agreed |
| A per-machine Sync link that opens that machine's row | Removes a scroll on large fleets | S, needs a row anchor on `/sync` |
| A "what changed on this machine" line on the card | Answers the first question after a sync | M, needs a bounded activity read |

## Coverage register

Every page or surface in this part is either a finding above or reviewed with no findings.

| Page or surface | Disposition |
| --- | --- |
| Machines, populated fleet | MACH-01 (phone toolbar); otherwise reviewed: attention sort, search, filter, card actions, agent list, update card. |
| Machines, focused (`?machine=`) | Reviewed, no findings. Host title, eyebrow, breadcrumb, one card, no global count. |
| Machines, empty | Reviewed, no findings. One Add a machine primary and a collapsed step-by-step alternative. |
| Machines, failed read | Reviewed, no findings beyond the shell's SHELL-01 frame (owned by the earlier part); Refresh status is present. |
| Add a machine dialog | Reviewed, no findings. Three steps, live status, check-again and done actions, 390 scroll and fixed footer. |
| Machine Commands dialog | MACH-02. Rescan, Live agent and Upgrade content reviewed; one footer primary, Escape and close work. |
| Machine Settings dialog | Reviewed, no findings. Updates, Sync, Inventory and Access; 44 px switches and actions on a coarse pointer. |
| Import a machine skill dialog | MACH-03. Source, save-to, private copies and revision history seen at 1440 and 390 in both themes; the request and approval steps were read from source. |
| Sync, populated | Reviewed, no findings. Heading sentence, one row per machine, switch labels, Retry, update and activity. |
| Sync, empty | Reviewed, no findings. One Start with your first machine card and Add a machine. |
| Sync, failed read | SYNC-01. |
| Skills, populated and empty | SKILL-02 (phone). Otherwise reviewed: add field, Active/Archived tabs, filters, row actions, Undo, Library tools. |
| Skills, failed read | SKILL-01. |
| Library, populated, empty and failed read | Reviewed, no findings. Search, status chips, per-item status, retry and empty next steps. |
| Backups, populated | BACKUP-02 and BACKUP-04. Overview, copies, destinations, schedule, runs and the fence banner reviewed. |
| Backups, unavailable | BACKUP-01. |
| Backups, failed read | BACKUP-03. |
| Account nav as met on Backups | Reviewed, no findings. Personal settings, the section list and the phone selector are sound. |
