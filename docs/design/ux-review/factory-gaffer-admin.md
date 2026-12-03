# Factory, Gaffer, Activity, Notifications, Account, Admin, Hosting and Community: UX review

Date: 3 December 2026. Baseline: `6ab07e20` (the Machines, Sync, Skills, Library and Backups part).
This is the Factory, Gaffer, Activity, Notifications, Account, Admin, Hosting and Community part of the staged UX
review. It changes no product code and adds no changelog fragment. The other areas are reviewed in their own parts.

## What this part covers

- Factory (`/factory`): the list of outcomes and pipelines, a pipeline's detail, the waiting and working sections, the
  New Factory outcome dialog, its plan and approval steps, delivery review and merge approval.
- Pathways (`/factory/pathways`, `/factory/pathways/new`, `/factory/pathways/<id>`): the list, editor and stage cards.
- Gaffer: the floating launcher, the chat panel in both sizes, the conversation history, Gaffer's settings in Account,
  the crew, the goal and outcome dialogs, and the Gaffer AI page.
- Activity (`/account/activity`) and the runs kept from retired Projects.
- Notifications (`/notifications`): the feed, unread filter, preferences and device push.
- Account: Profile, Agents, Gaffer AI, Password, Single sign-on, Sign-ins, API tokens, MCP access, Maintenance and
  Activity. Backups, Machines and Sync inside Account were reviewed in the earlier part and are referenced, not
  re-reviewed.
- Every Admin tab: Overview, Environments, System skills, Users, Team usage, Support, Notifications, Email, Backups,
  Move, Operator tokens, Instance settings and Activity.
- Hosting (`/hosting`, "Write a skill"), Community (`/community`) and the not-found page.

Out of scope, and left to their own parts: the signed-out entry pages, Home, Sessions and Desks, Machines, Sync, Skills
and Library, cross-page shell uniformity and overdrive. Findings from earlier parts that are met again are named by
their existing id and not restated.

## Method

- Read `PRODUCT.md` as the brief and `AGENTS.md` for house style; loaded the `impeccable` skill in critique and audit
  modes. Read `UI_AUDIT.md`, `docs/ux-review.md` and both earlier reports in this folder before looking at the current
  UI.
- Built the client at `6ab07e20` with `cd web && npm ci && npm run build`, served it with
  `npx vite preview --host 127.0.0.1 --port 4812 --strictPort`, and stopped that PID when the review ended.
- Drove the built UI with Playwright 1.65.0 and the existing `web/tests/helpers/workspace.mjs` fixture API. Fixture
  shapes were copied from `factory-pieces.e2e.mjs`, `gaffer-widget-ux.e2e.mjs`, `gaffer-outcome.e2e.mjs`,
  `pathways.e2e.mjs`, `inbox.e2e.mjs`, `account-*.e2e.mjs`, `admin-*.e2e.mjs`, `community.e2e.mjs` and
  `navigation.e2e.mjs`. No product code or test was changed.
- Each page was seen at 1440 px and 390 px, in light and dark, with realistic data; empty or first-run states were seen
  where the page has one. A forced failed read was seen on each page family (Factory, Activity, Notifications,
  Account Profile, Admin Overview, Write a skill and Community); the individual Admin tabs share the one status read.
  390 px runs used a coarse pointer (`hasTouch`).
- Screenshots under `shots/` are kept only where a finding cites one. They were taken at `deviceScaleFactor` 1 and
  named `<area>-<page>-<theme>-<width>-<state>.png`.

### Matrix walked

| Surface | 1440 light | 1440 dark | 390 light | 390 dark | Empty or first run | Failed read | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Factory list and detail | yes | yes | yes | yes | no outcomes | yes | One outcome with three pipelines, one waiting on a decision and one ready to merge |
| Factory outcome dialog | yes | yes | yes | yes | no crew | provider failure from tests | Outcome, Plan and Start steps; Gaffer planning and writing the plan were read from source and tests |
| Pathways list | yes | yes | yes | yes | no pathways | not forced | Three pathways, one off, one with a missing skill |
| Pathway editor | yes | yes | yes | yes | n/a | not forced | Stage cards, inspector, skill and prompt pickers |
| Gaffer launcher and chat | yes | yes | yes | yes | empty conversation | not forced | Closed and open; full screen on a phone |
| Gaffer AI settings | yes | yes | yes | yes | no crew | not forced | Provider, crew, session and merge choices |
| Activity | yes | yes | yes | yes | not forced | yes | Day groups, area chips and the kept Project runs |
| Notifications | yes | yes | yes | yes | not forced | yes | Feed, unread filter, preferences and a locked security notice |
| Account Profile | yes | yes | yes | yes | n/a | yes | Ten preferences in four groups |
| Account Agents | yes | yes | yes | yes | n/a | not forced | New-session defaults and the Gaffer chat switches |
| Account Password, Sign-ins, API tokens, MCP access | yes | yes | yes | yes | not forced | not forced | Collection panels with counts, search and chips |
| Account Single sign-on and Maintenance | yes | yes | yes | yes | SSO off | not forced | Linked and unlinked SSO read from source |
| Admin Overview | yes | yes | yes | yes | not forced | yes | Four cards, storage and stages |
| Admin Environments | yes | yes | yes | yes | not forced | shared ADM-02 | Host groups and server heartbeats |
| Admin System skills | yes | yes | yes | yes | not forced | shared ADM-02 | Catalogue and editor |
| Admin Users and single sign-on | yes | yes | yes | yes | not forced | shared ADM-02 | People list and the SSO form above it |
| Admin Team usage | yes | yes | yes | yes | not forced | shared ADM-02 | Adoption bars and the drift line |
| Admin Support | yes | yes | yes | yes | not forced | shared ADM-02 | Queue and conversation detail |
| Admin Notifications | yes | yes | yes | yes | not forced | shared ADM-02 | Instance defaults grouped by area |
| Admin Email | yes | yes | yes | yes | not forced | shared ADM-02 | Server form and outbox |
| Admin Backups | yes | yes | yes | yes | not forced | shared ADM-02 | The same Backups component as Personal settings |
| Admin Move | yes | yes | yes | yes | no copy chosen | not forced | Import, fence and the staged copy |
| Admin Operator tokens | yes | yes | yes | yes | not forced | shared ADM-02 | Create form and token list |
| Admin Instance settings | yes | yes | yes | yes | n/a | not forced | Settings panel, Approvals and Repository maintenance |
| Admin Activity | yes | yes | yes | yes | not forced | n/a | Search and area chips |
| Write a skill | yes | yes | yes | yes | no username, no skills | yes | Username claim, skill list, editor and import |
| Community | yes | yes | yes | yes | not forced | yes | Lists and skills tabs with counted chips |
| Not found | yes | yes | yes | yes | n/a | n/a | Any unknown path |

No page overflowed its viewport (`document.documentElement.scrollWidth <= innerWidth`) in any cell above. No page
raised an uncaught error in the fixture runs. Touch targets were not exhaustively measured in this part; the controls
with new touch behaviour (the Admin and Account section selectors, the notification chips and the Factory action bar)
were inspected at 390 with a coarse pointer and keep the product's 44 px sizing.

## Use cases walked

The nine use cases are shared across the staged review. This part owns use cases 4, 8 and 9.

### Use case 4: turn a goal into merged work in the Factory

Steps: 9. Waits: 2 (Gaffer's plan, and the first stage's session).

1. Open Factory from the main navigation, or ask Gaffer for a new outcome from a session.
2. Read the list: what waits for you, what is working and what is finished, and open one pipeline.
3. Choose New Factory outcome. The dialog opens on step 1, Outcome.
4. Describe the result, choose the project, agent, model and number of sessions.
5. Ask Gaffer to plan it, or switch to "Bring a plan from your agent" and paste one. Read the plan in step 2.
6. Adjust the pipelines, their stages and each stage's acceptance criteria, then start the work in step 3.
7. Watch the pipelines; when one waits on a decision, choose Move to next stage, ask Gaffer to look again, tell the
   agent or send it back.
8. Review delivery against the criteria, accept it, then approve the merge. Nothing merges before that approval.
9. Read the finished pipeline and its record, and save a good plan as a template or pathway.

Dead ends: none. The dialog says which of a provider, a ready machine and a project is still missing, and will not
start until they are there. A delivery review that cannot read its evidence says so and keeps the decision with the
person. Where it breaks: on a phone the floating Gaffer launcher sits over the waiting note and the right-hand end of
the detail's action bar (SHELL-02, owned by the entry part). The sticky action bar takes two rows at 390, which leaves
little of the note visible before scrolling; that is tight but content stays reachable.

### Use case 8: catch up on what happened and what needs you

Steps: 8. Waits: 2 (the notification read, and the activity read).

1. Notice the bell count in the top bar.
2. Open Notifications.
3. Read the unread notices; open one with a link, or mark one read in place.
4. Switch to Unread, then choose Mark all read.
5. Change what you hear about, and save the choices.
6. Open Account → Activity.
7. Filter the changes by area and read the day groups.
8. Open a run kept from a retired Project to see its worktrees.

Dead ends: none while both reads succeed. Where it breaks: if the notification read fails, the side panel still says
"No notification kinds are available to this account", which is false and reads like an account restriction
(NOTIF-01). On a phone the launcher covers the newest notification's body (SHELL-02). A kept Project run prints its
start time in a fixed British format rather than the account's date order and time zone (ACT-01).

### Use case 9: run the installation: people, mail, backups and a published skill

Steps: 10. Waits: 2 (the admin status read, and the outbox or backup run).

1. Open Instance administration from the account page.
2. Read Overview: version, database, skills.sh and topics.
3. Open Users and invite a person, choosing their role.
4. Set the single sign-on options and who may use a password.
5. Read Team usage to see which skills are earning their keep.
6. Open Email, set the one mail server, then read the outbox.
7. Set the instance's notification defaults.
8. Open Backups and take a copy, or check the schedule and findings.
9. Make an operator token or move the controller, if the installation needs it.
10. Open Write a skill, claim a publishing username, write or import a skill, and publish it; browse Community for
    published lists.

Dead ends: none in the happy path. Where it breaks: on Admin → Users the whole single sign-on form comes before the
people list, so the page's own task is below the fold at 1440 and a long scroll away at 390 (ADM-04). Admin's first
read failure is one raw error line with no retry (ADM-02). Admin's timestamps ignore the account's date order and time
zone (ADM-01). If Write a skill's first read fails, the page keeps the error and shows the username-claim form as if
the person had never claimed one (HOST-01), so the first action on the page is wrong.

## Findings

Severity is one of critical, major, minor, polish, overdrive. Size is S, M or L.

### ADM-04: Admin → Users puts the people list below the whole single sign-on form

- Severity: minor. Size: S.
- Page: Admin → Users, 1440 and 390.
- Use case hurt: 9, inviting a person and managing their access.
- Problem: the page is headed **Users** and its lede says "Invite people and manage their access", but the first
  thing on it is the complete **Single sign-on** form: provider, issuer, redirect address, button words, four
  checkboxes, role and name claim. The people list and every management action sit below that. At 1440 none of the
  list is visible on arrival; at 390 the first screen is only the top of the SSO panel. A person who opened Users to
  invite somebody has to work out that the thing they want is further down.
- Evidence: `web/src/lib/Admin.svelte:100-102` renders `AdminSso` before `AdminUsers`; shots
  `shots/admin-users-light-1440-default.png` and `shots/admin-users-dark-390-default.png`.
- Fix brief: keep the SSO panel in Users, but collapse it behind a "Single sign-on" disclosure or move it below the
  people list. The page's own heading, count and Invite action should be the first screen. Check 1440 and 390, with
  SSO configured and not.

### HOST-01: a failed Write a skill read shows the username-claim form

- Severity: minor. Size: S.
- Page: Write a skill (`/hosting`), first read fails.
- Use case hurt: 9, publishing a skill when the controller is already in doubt.
- Problem: `load()` records the error and clears `loading`, so the page keeps the red error line and then falls into
  the `!username` branch. It shows "What publishing gives you" and **Choose your publishing username**, with an
  enabled **Claim username** button, although the server may already have a username. There is no **Try again** and
  no separate failed-read frame, so the only safe recovery is a reload. The screenshot is a failed read that looks
  exactly like first run, with an error line above it.
- Evidence: `web/src/lib/Hosting.svelte:139`, `:414`, `:449`, `:457`; shot `shots/hosting-light-1440-error.png`.
- Fix brief: give the failed read its own state inside the page frame, with a **Try again** that calls `load()` and a
  line saying the publishing details could not be read. Do not render the claim form until a successful read says
  `username` is empty. Check 1440 and 390, light and dark.

### ACCT-01: a failed Profile read leaves an editable form of fallback values

- Severity: minor. Size: S.
- Page: Account → Profile, first read fails.
- Use case hurt: 9, trusting that personal settings are what the account holds.
- Problem: when `getProfile()` fails, the error is a single raw line above a fully rendered preferences form. The
  form keeps the values it started with (name from the user record, theme "Match this device", empty time zone, and
  so on), and **Save profile** stays enabled. Saving from that state can overwrite real preferences with the
  fallbacks. There is no **Try again**, no skeleton and no line saying the form is not the stored profile.
- Evidence: `web/src/lib/Account.svelte:132-149` (the failed read), `:392` (the error notice), `:395-403` (the form
  and Save); shot `shots/account-profile-light-1440-error.png`.
- Fix brief: on a failed first profile read, render the failure instead of the form, with **Try again** and a link to
  Home. Keep the last good form only if there is one. Check the failed read at 1440 and 390, light and dark.

### ADM-02: Admin's first read failure is one raw line and no retry

- Severity: minor. Size: S.
- Page: any Admin tab when `/api/admin/status` fails; seen on Overview.
- Use case hurt: 9, checking the installation when the controller is already unhappy.
- Problem: the page keeps its heading and tab row but the body is a single red notice carrying the server's raw
  error ("down"), with no sentence naming the page, no **Try again** and no link back. The tab row suggests every
  tab is available, but each will fail the same way. The only recovery is a reload.
- Evidence: `web/src/lib/Admin.svelte:93`; shot `shots/admin-overview-light-1440-error.png`.
- Fix brief: name the page ("The administration page could not be read"), show the guidance the rest of the product
  uses, and add **Try again** that calls `load()`. Keep the tab row. Check 1440 and 390, light and dark.

### NOTIF-01: a failed notification read claims there are no notification kinds

- Severity: minor. Size: S.
- Page: Notifications, first read fails.
- Use case hurt: 8, choosing what you hear about.
- Problem: the feed honestly says "Notifications unavailable" with **Try again**. Beside it the preferences card
  says "No notification kinds are available to this account", because `prefs` stayed empty after the same failed
  read. That sentence is false: the kinds exist and the read failed. It reads like an account restriction and hides
  that the panel is simply unread.
- Evidence: `web/src/lib/Notifications.svelte:192-193`, with the shared read at `:41-51`; shot
  `shots/notifications-light-1440-error.png`.
- Fix brief: when `loadError` is set, do not show the "No notification kinds" empty state; show a short "Your choices
  could not be read" with the same Try again, or leave the panel in its loading or last-good state. Check 1440 and
  390, light and dark.

### ADM-01: Admin and Gaffer crew timestamps ignore the account's date order and time zone

- Severity: minor. Size: S.
- Page: Admin Overview, Environments, Users, Email and Operator tokens, and the crew's last-saved line in Account → Gaffer AI.
- Use case hurt: 9, reading when a backup, mail send or person was last seen.
- Problem: these pages format visible dates with bare `new Date(ms).toLocaleString()`, so they use the browser's
  order, a 12-hour clock and the device time zone, regardless of Account → Profile. The same person sees "3 Dec
  2026, 08:06" on Personal settings and "12/3/2026, 8:06:14 AM" in Admin. Email and Overview also print seconds,
  which reads like a log line. `docs/ux-review.md` finding 5 fixed this class on Setups, Write a skill and the
  machine setup; Admin was not brought along.
- Evidence: `web/src/lib/AdminOverview.svelte:8`, `web/src/lib/AdminEnvironments.svelte:12`,
  `web/src/lib/AdminUsers.svelte:187`, `web/src/lib/AdminEmail.svelte:171`,
  `web/src/lib/AdminOperatorTokens.svelte:77`. The same bare format is on the Gaffer crew's last-saved line,
  `web/src/lib/GafferCrewSettings.svelte:152`; shots `shots/admin-overview-light-1440-default.png` and
  `shots/admin-email-light-1440-default.png`.
- Fix brief: pass `timeZone` and `dateFormat` from `App.svelte` into `Admin` and its panels, and use `formatWhen`
  (with a relative label where that is the useful fact). Drop seconds from ordinary last-seen and last-saved lines,
  and use the same helper for the Gaffer crew's last-saved line. Check a dmy, mdy and ymd account at both widths and
  themes.

### ACT-01: a kept Project run prints its start in a fixed British format

- Severity: polish. Size: S.
- Page: Account → Activity, Runs from Projects.
- Use case hurt: 8, reading when an old run started.
- Problem: the activity log above uses the account's day labels and time zone, but each kept run's "started" line
  calls `toLocaleString('en-GB', …)` directly. It ignores the account's date order and time zone, so it disagrees
  with the log it sits under. This is the same class as MACH-03 in the earlier part.
- Evidence: `web/src/lib/ActivitySection.svelte:165`; shot `shots/activity-runs-light-1440-default.png`.
- Fix brief: use `formatWhen(run.startedAt, timeZone, dateFormat)` for the absolute start, and keep a relative age
  beside it if that helps. Check dmy, mdy and ymd against the same run.

### ADM-03: Environments counts say "1 install locations" and "1 reports"

- Severity: polish. Size: S.
- Page: Admin → Environments.
- Use case hurt: 9, reading a one-machine installation accurately.
- Problem: the host summary always appends the plural ("1 install locations", "2 install locations") and the server
  heartbeat summary always says "1 reports". On the common one-machine installation both read wrong.
- Evidence: `web/src/lib/AdminEnvironments.svelte:23,31`; shot `shots/admin-environments-light-1440-default.png`.
- Fix brief: choose the singular for one, as the rest of the product does. Check a host with one and with several
  install locations, and one and several server reports.

### COPY-01: em dashes remain in select options on Account and Admin

- Severity: polish. Size: S.
- Page: Account → Profile, Account → Agents, Admin → System skills, Admin → Support.
- Use case hurt: 9, reading ordinary settings copy.
- Problem: `AGENTS.md` says UI copy uses no em dashes, but several options still separate the choice from its
  explanation with one: "On — occasional gestures and reactions", "No — start in the folder itself", "Built-in
  guidance — no install needed", "Open — ours to answer". The full stop or a colon already does this work elsewhere.
- Evidence: `web/src/lib/Account.svelte:425-433`, `web/src/lib/AgentsSettings.svelte:483-492`,
  `web/src/lib/AdminSystemSkills.svelte:50`, `web/src/lib/AdminTickets.svelte:221`; shot
  `shots/account-agents-light-1440-default.png`.
- Fix brief: replace each em dash with a full stop, a comma or a colon; keep the choice and the explanation. Check
  every select option on Account and Admin, not only these four.
- Note: `AdminEmail.svelte:171,174` also uses an em dash in a placeholder and a copied diagnostic line; fix those
  with the same sweep.

## Prior audits, rechecked

### `UI_AUDIT.md` (Machines)

`UI_AUDIT.md` is the Machines page and was settled id by id by the earlier part. Nothing in this part re-opens it.
`H4` (Open terminal is still not the card's filled primary) and `N4` (the overflow menu still lacks arrow-key
roving) remain open and belong to the Machines work, not here.

### `docs/ux-review.md`

- Findings 1, 2 and 4 (dead components, Sign-ins, Setups name) are fixed on the current tree. Finding 3 (Sync name)
  is fixed except for the two Commands links (MACH-02). Finding 5 (two settings pages ignored the account date
  format) is fixed where it was reported, but ADM-01 shows the same class still lives on every Admin tab, and ACT-01
  shows it in Activity's kept runs. This continues the finding rather than repeating it.
- Finding 6 (several sync entry points) is fixed because it is moot: the old sync controls are gone. Finding 7 (bell
  and Home waiting list) and finding 8 (Home fleet cards) remain deliberate and are not re-reported.
- Finding 9 (Skills and Library both list skills) remains open as a product question. Notifications does not take a
  side on it.

### The other earlier audits

- `docs/desk-terminal-ux-audit.md`: W-001 to W-004 and W-006 to W-010 and Q-1 to Q-6 remain open, and W-005 is partly
  implemented (match counting, no regex); they are owned by the Sessions and Desks part. No terminal surface is
  re-reported here.
- `docs/design/agents-home/fidelity-audit-1.md`: F1 and F4 remain open and are owned by the cross-page uniformity
  part. Home is not re-reviewed here.
- `docs/design/ux-review/machines-sync-skills.md`: BACKUP-01 to BACKUP-04 are still present. Admin → Backups uses
  the same `Backups` component, so the raw `warning` chip (BACKUP-04) and the **Check destinations** action on a key
  warning (BACKUP-02) are visible there too. They are referenced, not counted again as new findings.

## Overdrive ideas, not recommended for this pass

| Idea | Why it would help | Cost |
| --- | --- | --- |
| One shared "instance health" strip above every Admin tab | Saves a trip to Overview when a tab fails or a job is late | M, needs a small read and a place in the page frame |
| Make the Admin section nav a two-level menu on a desktop too | Thirteen flat tabs are hard to scan and two levels already exist in Account | S, changes only navigation |
| A "what changed since your last visit" line at the top of Activity | Makes catching up a glance instead of a scan | M, needs a stored last-visit time |
| Show a notification's absolute time on hover or in the row | Relative ages alone cannot place a notice in a day | S, pass the account format through Notifications |

## Coverage register

Every page or surface in this part is either a finding above or reviewed with no findings.

| Page or surface | Disposition |
| --- | --- |
| Factory list and detail | Reviewed, no findings beyond SHELL-02 on a phone. List sections, counts, stage pipeline, waiting card, action bar, history and templates checked. |
| Factory outcome dialog | Reviewed, no findings. Three steps, Describe / Bring a plan, project and agent pickers, crew line and the plan review. |
| Pathways list | Reviewed, no findings. Rows, stage chips, on/off switch, Duplicate/Delete menu, empty state. |
| Pathway editor | Reviewed, no findings. Stage cards, inspector, palette, save and conflict handling seen in the fixture run and read in the tests. |
| Gaffer launcher and chat | Reviewed, no findings beyond SHELL-02. Closed launcher, open panel, full-screen phone panel, history, options, worker messages and context. |
| Gaffer AI settings and crew | Reviewed, no findings. Provider, crew tiers, session policy and merge policy; the crew save date is the same raw-date class as ADM-01 but not visible until a save, so it is noted there for the sweep. |
| Gaffer goal and floor review | Reviewed, no findings. Goal states, a failed review, advice, progress, followed sessions and the floor review were read from source and the `gaffer-goal` and `gaffer-floor` suites. |
| Gaffer conversation history, context and worker messages | Reviewed, no findings. History list, context sharing, worker messages and the permission dialogs were read from source and the `gaffer-widget-ux` suite. |
| Activity and kept Project runs | ACT-01. Otherwise reviewed: day groups, area chips, automatic retry, empty state and run detail. |
| Notifications | NOTIF-01 on a failed read. Otherwise reviewed: feed, unread filter, mark all read, preferences, locked security notice, device push and phone layout. |
| Account Profile | ACCT-01 on a failed read; COPY-01. Otherwise reviewed: ten preferences, grouping, save and phone layout. |
| Account Agents | COPY-01. Otherwise reviewed: new-session defaults, model picker, worktree defaults and the Gaffer chat switches. |
| Account Gaffer AI | Reviewed, no findings beyond the crew date noted under ADM-01. Provider, crew, session and merge settings. |
| Account Password | Reviewed, no findings. Three fields, mismatch message and session sign-out notice. |
| Account Single sign-on | Reviewed, no findings. Linked, unlinked and no-password states; the linked date uses a raw locale call, part of the ADM-01 sweep. |
| Account Sign-ins | Reviewed, no findings. Counts, search, this/other chips, sign out and sign out the others; dates use the account format. |
| Account API tokens | Reviewed, no findings. Create card, count, search, used/never chips and revoke. |
| Account MCP access | Reviewed, no findings. Connections, kind chips, pause/resume and the Factory permissions; the page label says MCP access and the panel says AI tool connections, recorded in the [vocabulary](README.md#vocabulary). |
| Account Maintenance | Reviewed, no findings. Worktree scan and scheduled clean-up. |
| Account Backups, Machines and Sync | Reviewed by the earlier part; referenced, not re-reported. |
| Admin Overview | ADM-01; ADM-02 on a failed read. Otherwise reviewed: four cards and the stage line. |
| Admin Environments | ADM-01; ADM-03. Otherwise reviewed: host groups, install locations, server heartbeats and empty state. |
| Admin System skills | COPY-01. Otherwise reviewed: catalogue, search, editor, save-in-reach and disabled skills; the editor was read from source and tests. |
| Admin Users | ADM-04; ADM-01. Otherwise reviewed: invite, roles, disable, password reset and the person list. |
| Admin Team usage | Reviewed, no findings. Counts, search, list and tag filters, adoption bars and the drift disclosure. |
| Admin Support | COPY-01. Otherwise reviewed: queue, chips, search, conversation, assignment and notes. |
| Admin Notifications | Reviewed, no findings. Defaults grouped by area, locked security notice and save. |
| Admin Email | ADM-01; COPY-01 in one copied line. Otherwise reviewed: server form, connection test, DNS check and outbox. |
| Admin Backups | Inherits BACKUP-02 and BACKUP-04 from the earlier part; no new finding. |
| Admin Move | Reviewed, no findings. Import, check and stage, fence and live-source tick. |
| Admin Operator tokens | ADM-01. Otherwise reviewed: create form, expiry, last used and revoke. |
| Admin Instance settings | Reviewed, no findings. Six settings, Approvals, branch pruning and the software mirror. |
| Admin Activity | Reviewed, no findings. Counts, search, area chips and the newest-100 note. |
| Write a skill, empty | Reviewed, no findings. The two panels and the install example. |
| Write a skill, populated | Reviewed, no findings. Skill list, search and filters, editor, file list, import and the draft/published marks. |
| Write a skill, failed read | HOST-01. |
| Community, lists and skills | Reviewed, no findings. Counted tabs, search, list rows, skill cards, save to library and install commands. |
| Community, empty and failed read | Reviewed, no findings. Honest empty copy and a Try again on failure. |
| Not found | Reviewed, no findings. Ordinary page frame, one Back to Home; the eyebrow "Not found" repeats the heading but reads as a group, not a second title. |
