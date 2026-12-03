# Cross-page uniformity and overdrive: UX review

Date: 3 December 2026. Baseline: `09d5954c` (the Factory, Gaffer, Activity, Account, Admin, Hosting and Community part).
This is the cross-page part of the staged UX review. It changes no product code and adds no changelog fragment.

This part answers three questions across the whole product, rather than re-reviewing any one page:

- Where do two pages solve the same job in different ways, and which solution should the product keep?
- Where does a use case cross from one area to another, and does the hand-off work?
- Which ideas would make the product feel better than consistent, and what would they cost?

The page-level evidence is in the three area reports. This report cites those findings by their existing ids and does
not restate them. It adds only findings that exist because of the comparison.

## Method

- Read the three reports: [entry-home-sessions.md](entry-home-sessions.md),
  [machines-sync-skills.md](machines-sync-skills.md) and [factory-gaffer-admin.md](factory-gaffer-admin.md).
- Read `PRODUCT.md` as the brief and `AGENTS.md` for house style.
- Built the client at `09d5954c` with `cd web && npm run build`, served it with
  `npx vite preview --host 127.0.0.1 --port 4831 --strictPort`, and stopped it by its own PID.
- Drove the built UI with Playwright 1.64.1 and the existing `web/tests/helpers/workspace.mjs` fixtures to check the
  hand-offs that leave one area for another: Home to Machines, Skills to Sync, Account to Admin, the bell to
  Notifications, Write a skill to Community, and the links inside Admin.
- Every page in scope was seen at 1440 px and 390 px, in light and dark, in the part that owns it. Each part's matrix
  records that walk; this part does not repeat it. Screenshots cited here are the ones the parts already keep under
  `shots/`.
- Fixtures only: no live controller, machine, provider, mail server, backup destination or single sign-on provider was
  contacted. Real planning, stage sessions, mail sends, backup runs, SSO linking and a controller move are unverified.
  Use case 4's plan, delivery-review and merge internals were read from source and the existing suites, not driven.

## What is already uniform, and should stay so

These are the patterns that hold across areas. They are the baseline the decisions below protect.

- The primary action sits at the top right of the page, or under the heading on a phone.
- An empty state offers one next action, in the same visual grammar, on every area.
- The shell is one shape: fixed bottom tabs on a phone, top tabs on a desktop, a compact top bar for an open session or
  desk, an avatar for personal settings and administration, and one More sheet for the rest.
- Collection pages share one grammar: a count, a search, counted chips, rows, and a clear-filters empty state. Admin's
  Support, Email outbox, Users, Team usage and Activity, and Account's Sign-ins, API tokens and MCP access, all use it.
- Settings pages share one grammar: a panel with its primary save in the panel head, and the phone keeps the save in
  reach.
- Product marks (`✓ ! ✕ · …`), the design tokens, 44 px touch targets on coarse pointers, and the light and dark
  themes are applied everywhere the review looked.
- The page frame, eyebrow and heading order is the same on ordinary pages, including Not found.
- The account's date and time preference is honoured on the surfaces that use `formatWhen` and the relative helpers.

## Where the same job is solved differently

Each row picks one solution to keep and gives the reason. "Keep" is a recommendation for the next pass, not a change
made here.

| Job | Where it diverges | Keep | Reason | Findings |
| --- | --- | --- | --- | --- |
| Showing a first read failure | Nine pages use nine behaviours: a bare unscoped notice (Home and every route), a heading and one line with no retry (Sync), a red line over a blank panel (Skills), a red line over an editable fallback form (Profile), a red line over the first-run form (Write a skill), a false empty preference panel (Notifications), a raw admin line (Admin), a whole-page sentence with no retry (Backups) and a false next run (Backups when unavailable) | One failure state in the page frame: name the page, keep the heading and section nav, offer **Try again** and **Back to Home**, and never render an empty or editable fallback until a read has succeeded | A failed read is the same event everywhere. The differences force a person to learn each page's failure shape and, on three pages, invite them to overwrite or misread real data | UNI-01, SHELL-01, SYNC-01, SKILL-01, BACKUP-03, ACCT-01, ADM-02, HOST-01, NOTIF-01 |
| Wording the recovery action | **Reload page**, **Try again**, **Retry now**, **Refresh status**, **Check again**, **Open compare & sync** | **Try again** for a failed read or a failed action; **Retry now** only for a dropped connection; **Refresh status** only for a manual fleet refresh; no third synonym | Recovery is one job. A person should not have to work out whether Reload, Retry, Refresh and Check mean the same thing | UNI-04 |
| Formatting a visible date or time | `formatWhen`, `agoLabel`/`ago`, bare `toLocaleString()`, and `toLocaleString('en-GB', …)` all appear; Admin, the import revision history and the kept Activity runs ignore Account → Profile | One account formatter: `formatWhen` for an absolute time, the relative helper for recency, in the account's time zone and date order, with seconds only where they are the point | The same person currently sees two different times for the same event on two pages. A date is not an area-specific fact | UNI-02, MACH-03, ADM-01, ACT-01 |
| Saying a person is needed | **Waiting for you** (Home, Desks, Factory), **Needs you** (bell, Sessions, chat), **Needs a look** (Sync heading, Skills filter, Gaffer review), **Needs attention** (Machines filter, Backups) | **Waiting for you** for a session, desk or Factory stage that waits on the person; **Needs attention** for a machine, backup or installation fault | The two audiences are real: work waiting on you, and equipment that needs a look. Four names for two states is not. The bell and Sync heading are the main offenders | UNI-03, SHELL-03 |
| Saying a session has ended | **Finished**, **Ended**, **Exited 0** | **Finished** for the state; the exit code stays as detail under it | One state, one word. The exit code is useful, but it is not the state's name | SHELL-03 |
| Naming the board | **Planning board** and **Board** | **Board** | The second strip already calls it Board, and the first strip controls whether the board is shown, not what it is | HOME-02 |
| Creating a new thing | **New session**, **New desk**, **New Factory outcome**, **New pathway** on one side; **Add a machine**, **Add a skill**, **Add a project**, **Invite** on the other | **New** for a unit of work the product will run; **Add** for bringing something that already exists into the workspace | The distinction is already coherent. Keep it, and do not let a new page drift to the other verb | Entry, Home, Machines, Factory registers |
| Heading two kinds of account creation | Owner setup and member sign-up both say **Create your account** and **Create account** | **Create the owner account** for setup; **Create your account** for a member | Two different accounts should not share a heading, a document title and a submit label | ENTRY-01 |
| Printing an invite role | Raw lower-case **member** in the join summary, capitalised roles elsewhere | **Member** (and Owner, Admin, Viewer) in copy | A role is a named thing in the product, not a raw field value | Vocabulary: roles |
| Putting the page's own task first | Admin → Users renders the whole single sign-on form above the people list; Account panels and collection pages put their task first | The page's heading, count and primary action come first; settings that are not the page's task sit below it or behind a disclosure | A person who opens Users to invite somebody should not have to scroll past identity setup to find the people | ADM-04 |
| Navigating a long settings area | Account uses a short grouped section list that becomes one selector on a phone; Admin uses thirteen flat tabs | The Account section grammar: grouped, scannable, one labelled selector at phone width | Both areas are settings areas with more sections than a row can carry. Account solved it; Admin has not adopted it | UNI-05 |
| Telling first run from a failed read | Write a skill shows the username-claim form after a failed read; Notifications claims no kinds exist; Profile shows editable fallbacks | First run only after a successful read says the account is empty; a failed read keeps its own state | This is a special case of UNI-01, but it is the most damaging one: the page invites an action that may overwrite or duplicate real data | HOST-01, NOTIF-01, ACCT-01 |
| Showing phone control strips | Home's board strip and the Sessions chips hide their last option behind a scrollbar-less overflow; Backups and Admin tabs wrap | Wrap to a second row, or show an edge fade and a reachable scroll cue | A hidden option is not a discoverable option. Wrapping is already the house answer elsewhere | HOME-01 |
| Letting the floating Gaffer launcher sit over content | The launcher covers links, cards and the Factory phone action bar; other fixed controls reserve space | Reserve a bottom-right content inset on pages that show the launcher | A control that hides another control is a collision, not a feature | SHELL-02 |
| Repeating one count | Home says the waiting count in the header, the section head and the empty line; elsewhere the count appears once | One place for the count, with the sentence carrying the state | Repetition reads as three facts until the person checks that they agree | HOME-03 |

## Vocabulary: one term per concept

This is the working list from the parts, folded into one table and settled. The same table is the front-page reference in [README.md](README.md#vocabulary).

| Area | Concept | Seen as | Keep |
| --- | --- | --- | --- |
| Shell | The signed-in product | workspace, your workspace | **workspace** |
| Shell | The self-hosted server | installation, instance | **installation** (the area names Instance administration and Instance settings are kept as proper names) |
| Shell | Account roles | owner, admin, member, viewer, raw lower-case | **Owner**, **Admin**, **Member**, **Viewer** (capitalised in copy) |
| Shell | Signing in | sign in, log in | **sign in** |
| Shell | Creating a member account | create account, create your account | **Create your account** |
| Shell | Creating the owner account | create your account (also used for setup) | **Create the owner account** |
| Shell | Opening the workspace | open your workspace | **Open the workspace** |
| Shell | Asking for an account | request an invite, ask your admin | **Request an invite** |
| Shell | Accepting an invitation | join, join the workspace | **Join the workspace** |
| Shell | Resetting a password | reset, choose a new password | **Choose a new password** |
| Shell | The signed-in landing page | Home, welcome | **Home** |
| Shell | The session list view of Home | Continue working | **Continue working** |
| Shell | The board surface | Planning board, Board | **Board** |
| Shell | Board stages | Backlog, Active, Finished | **Backlog**, **Active**, **Finished** |
| Shell | Work waiting on the person | Waiting for you, Needs you, needs you | **Waiting for you** |
| Shell | A session that has ended | Finished, Ended, Exited 0 | **Finished** (exit code only as detail) |
| Shell | Live work | Running, Working, Active | **Running** for a session; **Active** only for the board stage |
| Shell | A figure that is not live | last known | **last known** |
| Shell | Trying to reach a machine again | Reconnecting, Connection lost | **Reconnecting** |
| Shell | An idle agent | Ready, Ready for a job | **Ready** |
| Shell | One session and its views | session, agent session, chat, terminal, TUI | **session**; **chat** and **terminal** only for the view |
| Shell | The session sidebar | Your sessions, session navigation | **Your sessions** |
| Shell | A folder on a machine | Projects, project, folder project | **project** |
| Shell | Adding a project | Manage projects, Add a project, Add | **Add a project** |
| Shell | A saved set of terminals | desk | **desk** |
| Shell | Desk structure | tabs, panes, shells | **tabs**, **panes**, **shells** |
| Shell | Sending one input everywhere | Type in all panes | **Type in all panes** |
| Shell | Arranging panes | Layout, presets, zoom | **Layout** |
| Shell | Autosave state | saved, Saving…, Not saved yet, last change not saved | **saved** |
| Shell | A desk starting point | From a template, template | **template** |
| Shell | Creating a unit of work | New session, New desk, New, Start an agent session | **New session** / **New desk** |
| Shell | Capturing work before starting | Plan a session, Plan your next move, Add to backlog | **Plan a session** |
| Shell | The instruction to an agent | prompt, brief, job | **prompt** |
| Shell | A connected computer | machine, host, fleet | **machine** (host is its name) |
| Shell | An agent and its properties | agent, tool, model, effort | **agent**; **model** and **effort** as properties |
| Shell | Secondary navigation | More | **More** |
| Shell | The docs link | Documentation, Docs | **Documentation** |
| Machines | One agent's reported skill folder | install location, agent report, group | **install location** |
| Machines | What a machine last told the controller | report, scan, last report | **report** |
| Machines | Connecting a machine | Add a machine, Connect a machine | **Add a machine** |
| Machines | The manual path | set up a machine by hand, step-by-step setup | **Set up a machine by hand** |
| Machines | The one-use machine code | enrolment code, enrol, Enrol again | **enrolment code**; **enrol** |
| Machines | A machine fault | needs attention, needs a look | **Needs attention** |
| Machines | A machine not reporting | offline, Sync agent offline, Machine offline | **Offline** |
| Machines | A machine following the library | in sync, Skills in sync, Everything is in sync | **In sync** |
| Machines | Unknown sync state | Skill sync not confirmed | **Skill sync not confirmed** |
| Machines | Library selection states | Active, Archived, Parked | **Active** and **Archived** (Parked only in the upgrade notice) |
| Machines | The wider and narrower lists | Library, Skills | Both: **Library** is every owned item, **Skills** is the skill list |
| Machines | Bringing a machine's skill in | Import a machine skill, private copies | **Import a machine skill** |
| Machines | The fleet sync view | Sync, Compare & sync | **Sync** |
| Machines | Backup nouns | copy, backup, run, destination, retention | **copy**, **run**, **destination**, **retention** |
| Machines | Backup verb and result | back up, take a copy | **back up** (verb); **copy** (noun) |
| Factory | The goal-to-merge area | Factory, factory | **Factory** |
| Factory | The unit of work and its proposal | outcome, goal, plan | **outcome** for Factory work; **goal** for what Gaffer follows; **plan** for the proposal |
| Factory | A line of work and one step | pipeline, stage, step | **pipeline** and **stage** |
| Factory | A saved reusable line | pathway | **pathway** |
| Factory | Checking and merging | approval, delivery review, merge | **delivery review**, then **merge approval** |
| Factory | The saved agent choice | crew, tier, heavy, standard, light | **crew**; **tier** with the three names |
| Factory | The agent doing a stage | worker, stage agent, session | **session** for where it runs; **agent** for who runs |
| Gaffer | The feature and its settings | Gaffer, Gaffer AI, Your Gaffer settings | **Gaffer**; **Gaffer AI** only for the settings page |
| Account | A recorded change | Activity, change, event, area | **Activity** for the page; **change** in sentences; **area** for the filter |
| Account | A notice and its category | notification, unread, notification kind | **notification**; **notification kind** |
| Account | Whose choices are being set | notification defaults, What you hear about | **notification defaults** for the instance; **What you hear about** for the person |
| Account | The person's own settings | Personal settings, Account | **Personal settings** |
| Account | The operator area, its tab and its shorthand | Instance administration, Admin, Instance settings | **Instance administration** for the area; **Instance settings** for the tab; **Admin** only as the footer shorthand |
| Account | The people who run the instance | staff, owner, admin, member, viewer | **staff** for the audience; role names as roles |
| Account | The machines and heartbeats tab | Environments, scanned machines, install location, server heartbeat | **Environments** for the tab; **machine**, **install location** and **server heartbeat** in copy |
| Account | A token for the controller | operator token | **operator token** |
| Account | The external sign-in method | single sign-on, identity provider, SSO | **single sign-on**; **identity provider** for the service |
| Account | The mail queue and server | outbox, mail server | **outbox**, **mail server** |
| Account | Moving the controller | Move, controller | **Move** for the tab; **controller** for the server |
| Account | The people tab | Users, Invite people, people | **Users** for the tab; **people** in sentences |
| Account | AI tool connections | MCP access, AI tool connections | **MCP access** |
| Public | Writing and publishing a skill | Write a skill, Hosting | **Write a skill** |
| Public | Publishing names and states | publishing username, published, draft | **publishing username**; **published** and **draft** |
| Public | The public catalogue | Community, public list, save to library | **Community**; **public list**; **Save to your library** |
| Public | The missing-page page | Page not found, Not found | **Page not found** for the heading; **Not found** for its group |
| Internal | The operator fence | FenceStrip | **FenceStrip** (internal name; never shown as a word) |


## Cross-page findings

These are the findings that only exist when two areas are compared. They are ranked by reach, not by page.

### UNI-01: a failed first read has nine different shapes

- Severity: minor. Size: M.
- Pages: every routed page on a failed first read; the worst cases are Sync, Skills, Backups, Account → Profile, Admin,
  Write a skill and Notifications. Seen at both widths and themes in the part reports.
- Use cases hurt: 1, 3, 5, 6, 7, 8 and 9, always at the moment the controller is already in doubt.
- Problem: the product has no shared failure state. The variants are:
  - a bare notice with no page frame, no page name and only **Reload** (SHELL-01);
  - a heading and one line with no retry (SYNC-01);
  - a red line over a blank panel with no retry (SKILL-01);
  - a whole-page sentence with no retry (BACKUP-03);
  - a red line over an editable form of fallback values with Save still enabled (ACCT-01);
  - a red line over the first-run username-claim form (HOST-01);
  - a feed that says it is unavailable while the preference panel claims no kinds exist (NOTIF-01);
  - a raw admin error line under a tab row that suggests every tab still works (ADM-02);
  - an unavailable backup that still shows a next run (BACKUP-01).
  Each page also chooses a different word for recovery: Reload, Try again, Retry now, Refresh status.
- Evidence: `web/src/lib/PageLoadError.svelte:5`, `web/src/lib/sync/SyncPage.svelte:147`,
  `web/src/lib/skills/SkillsPage.svelte:604`, `web/src/lib/Backups.svelte:519`,
  `web/src/lib/Account.svelte:132`, `web/src/lib/Hosting.svelte:414`,
  `web/src/lib/Notifications.svelte:192`, `web/src/lib/Admin.svelte:93`; the source lines and shots for each variant
  are in the cited findings; representative shots are
  `shots/home-error-light-1440-error.png`, `shots/sync-error-light-390-error.png`,
  `shots/skills-error-light-390-error.png`, `shots/backups-error-light-1440-error.png`,
  `shots/account-profile-light-1440-error.png`, `shots/hosting-light-1440-error.png`,
  `shots/notifications-light-1440-error.png` and `shots/admin-overview-light-1440-error.png`.
- Fix brief: build one failed-read state in the page frame and use it everywhere. It names the page, keeps the heading
  and section navigation, shows **Try again** and **Back to Home**, keeps the last good content if there is any, and
  never renders an empty or editable fallback until a read succeeds. The eight page fixes above become instances of
  this one component. Check Home, Sync, Skills, Backups, Profile, Admin, Write a skill and Notifications at 1440 and
  390, light and dark.

### UNI-02: the account date and time preference stops at some page boundaries

- Severity: minor. Size: M.
- Pages: Admin Overview, Environments, Users, Email and Operator tokens; the Gaffer crew's last-saved line; the private
  copy revision history; the kept Project runs in Account → Activity. The rest of the product uses the account format.
- Use cases hurt: 6, 8 and 9, reading when a thing happened.
- Problem: some surfaces call `formatWhen` with the account's time zone and date order. Others call bare
  `toLocaleString()` or `toLocaleString('en-GB', …)`. The same event can read "3 Dec 2026, 08:06" on one page and
  "12/3/2026, 8:06:14 AM" on the next. Seconds appear on ordinary last-seen lines, which reads like a log.
- Evidence: `web/src/lib/AdminOverview.svelte:8`, `web/src/lib/AdminEnvironments.svelte:12`,
  `web/src/lib/AdminUsers.svelte:187`, `web/src/lib/AdminEmail.svelte:171`,
  `web/src/lib/AdminOperatorTokens.svelte:77`, `web/src/lib/GafferCrewSettings.svelte:152`,
  `web/src/lib/MachineSkillImports.svelte:117`, `web/src/lib/ActivitySection.svelte:165`; shots
  `shots/admin-overview-light-1440-default.png`, `shots/admin-email-light-1440-default.png` and
  `shots/activity-runs-light-1440-default.png`.
- Fix brief: pass the account's `timeZone` and `dateFormat` through the page frame and use the one formatter
  everywhere. Use a relative age where recency is the useful fact, and drop seconds from last-seen and last-saved
  lines. Check a dmy, mdy and ymd account on one Admin tab, the import history, Activity and the crew line.
- Ties: MACH-03, ADM-01 and ACT-01 are the page-level findings this one joins.

### UNI-03: two states are named four ways across areas

- Severity: minor. Size: S.
- Pages: Home, Sessions, Desks, Factory, the bell, Machines, Sync, Skills and Backups.
- Use cases hurt: 2, 3, 5 and 8, learning what a count or a filter means.
- Problem: "Waiting for you", "Needs you" and "needs you" all mean a session or desk waiting on the person. "Needs a
  look" and "Needs attention" both mean a machine or backup fault. The bell is named **Needs you** while Home's list
  beneath it is **Waiting for you**; Sync's heading says "needs a look" while the Machines filter says "Needs
  attention".
- Evidence: `web/src/lib/shell/Bell.svelte:65,73`; `web/src/lib/sync/syncPage.ts:36` (the Sync heading sentence); the
  Machines filter at `web/src/lib/MachineFleet.svelte:342`; the Skills filter at
  `web/src/lib/skills/SkillsPage.svelte:648`; the Gaffer review at `web/src/lib/terminal/GafferProgress.svelte:34`;
  shots `shots/home-home-light-1440-default.png`, `shots/sessions-list-light-390-default.png`,
  `shots/desks-list-light-390-default.png` and `shots/sync-error-light-390-error.png`.
- Fix brief: keep **Waiting for you** for work that waits on the person, and **Needs attention** for a machine, backup
  or installation fault. Rename the bell and its panel to **Waiting for you**, the Sessions filter and chat card to the
  same, and the Sync heading and Skills filter to **Needs attention**. Check that a screen reader hears two terms for
  two states across all nine pages.
- Ties: this is SHELL-03 seen from across the product. The earlier part owns the Home, Sessions and Desks instances;
  this finding owns the bell and the machine-side instances.

### UNI-04: recovery verbs multiply across areas

- Severity: polish. Size: S.
- Pages: the load-error frame, Sync, Skills, Backups, Activity, Machines, the terminal and the desk.
- Use cases hurt: 1, 3, 5, 6, 7 and 9, whenever something failed and the person wants it to try again.
- Problem: the same act is **Reload page**, **Try again**, **Retry now**, **Refresh status**, **Check again** and
  **Open compare & sync**. **Try again** is already the dominant word in the source. The exceptions are the frame's
  **Reload page**, the fleet's **Refresh status**, the reconnect **Retry now** and the stale **Open compare & sync**.
- Evidence: `web/src/lib/PageLoadError.svelte:5`; `web/src/lib/MachineFleet.svelte` Refresh status;
  `web/src/lib/terminal/TerminalPane.svelte:130` Retry now; `web/src/lib/MachineCommands.svelte:94` and
  `web/src/lib/MachineSetup.svelte:510` compare & sync; shots `shots/sync-error-light-390-error.png` and
  `shots/hosting-light-1440-error.png` show two of the failure shapes side by side.
- Fix brief: **Try again** for a failed read or a failed action; **Retry now** only for a dropped connection;
  **Refresh status** only where the action really is a manual refresh of a live fleet; replace the two
  compare & sync labels with **Open Sync**. Check the failure and reconnect states on Home, Sync, Skills, Backups,
  Activity and a terminal.
- Ties: MACH-02 is the stale label; this finding is the vocabulary rule around it.

### UNI-05: Account and Admin solve section navigation differently

- Severity: polish. Size: M.
- Page: every Admin tab, compared with every Account section.
- Use case hurt: 9, moving around the installation.
- Problem: Account groups its sections into a short list that becomes one labelled selector on a phone. Admin renders
  thirteen flat tabs in one row at 1440 and one labelled selector at 390. The two areas are the same kind of settings
  area, but Admin's row is harder to scan and has no grouping, while its phone selector works well.
- Evidence: `web/src/lib/Account.svelte:38-43`; `web/src/lib/Admin.svelte:30,86`; shots
  `shots/admin-users-light-1440-default.png` and `shots/account-agents-light-1440-default.png`; the part report
  records the 13-tab row and the phone selector at [factory-gaffer-admin.md](factory-gaffer-admin.md).
- Fix brief: adopt the Account section grammar in Admin: group the tabs (for example Overview, People, Work, System and
  Records) and let the same group headings become the phone selector's labels. Keep every current tab name. Check the
  row and selector at 1440, 834 and 390 in both themes.
- Ties: this is also the overdrive idea "make the Admin section nav a two-level menu on a desktop too"; it is listed
  here because it is a uniformity fix, not only an enhancement.

## Use cases across page boundaries

The nine use cases are shared across the staged review. Each part walked the steps it owns. This part re-walked them
across the hand-offs, in the built UI where a hand-off is a link, and from the part reports and source where it is a
state change.

### Use case 1: come to a fresh instance, create the owner account and connect the first machine

Steps: 15 (the entry part's 9 and the machine part's 7, sharing the landing on Home). Waits: 3 (account creation and
the first Home read, machine enrolment, first scan).

Hand-offs: setup → Home (good; the person lands on Home, not a dead end), Home → Machines via **Add a machine** (the
link is present and opens the dialog; checked in the built UI), dialog → machine card (good; the card is marked just
added), card → terminal or agent (good).

Where it breaks: the first Home repeats the empty waiting count three times before the person can start anything
(HOME-03). The phone toolbar that starts the machine journey wraps into an uneven stack (MACH-01). Nothing else breaks
the hand-off. The setup heading shares its words with member sign-up (ENTRY-01), which is the first impression of the
boundary.

### Use case 2: accept an invitation and join a team

Steps: 8. Waits: 1 (reading the invitation, then joining).

Hand-offs: invite mail → join page (good; the page shows the inviter and role), join → Home (good; the person lands on
Home).

Where it breaks: the role is printed raw as "Role: member" while every other role name is capitalised (patterns
conflict 5). Home then repeats the waiting count as in use case 1 (HOME-03). The boundary itself holds.

### Use case 3: return to ongoing work and carry it on

Steps: 10. Waits: 3 (session list, chat stream, terminal attach), plus the desk read.

Hand-offs: Home → Sessions (good), Sessions → chat (good), chat → terminal (good), Sessions → Desks when every session
belongs to a desk (good; the list says so and points at Desks), Desks → open desk (good).

Where it breaks: the phone focus title truncates to about ten characters (SESS-01); an open desk on a phone hides the
save state and the ordinary navigation (DESK-01, DESK-02). The Home board strip and the Sessions chips hide their last
option at 390 (HOME-01), and Home's two view controls read as two tab bars (HOME-02). The Gaffer launcher covers the
end of a row or card on all three surfaces (SHELL-02).

### Use case 4: turn a goal into merged work in the Factory

Steps: 9. Waits: 2 (Gaffer's plan and the first stage's session).

Hand-offs: main navigation or Gaffer → Factory (good), Factory → New Factory outcome (good; the dialog names what is
missing), plan → stage sessions (good; the stage records where it runs), stage → delivery review → merge approval
(good; the decision stays with the person).

Where it breaks: on a phone the Gaffer launcher sits over the waiting note and the right end of the action bar
(SHELL-02), and the sticky action bar takes two rows, leaving little of the note visible before scrolling. The plan,
delivery-review and merge internals were read from source and the existing suites, not driven, so this boundary is the
least verified in the review.

### Use case 5: keep every machine following the library

Steps: 7. Waits: 2 (the first Sync read and the poll after an action).

Hand-offs: Skills "machines need a look" chip → Sync (good), Machines subnav → Sync (good), Sync → Machines (good),
Add a machine → Sync activity (good).

Where it breaks: a failed Sync first read is a heading and one line with no retry (SYNC-01). The two Commands links
still say **Open compare & sync** and point at the legacy address (MACH-02). The same state is "needs a look" on Sync
and "Needs attention" on Machines (UNI-03). The phone Machines toolbar is uneven (MACH-01).

### Use case 6: add a skill and manage what the machines keep

Steps: 8. Waits: 2 (the skill read and the machines installing or removing).

Hand-offs: Skills add → Sync chip or Sync page (good), Skills → Library (good), Library → Write a skill (good; Library's
empty state links to it), Write a skill → Sync (good; the saved notice links to the sync status).

Where it breaks: a failed Skills read leaves an empty panel with no retry (SKILL-01); a phone hides the Active/Archive
rule and the row action names (SKILL-02); the private-copy revision dates ignore the account format (MACH-03). The
Skills and Library overlap remains an open product question (`docs/ux-review.md` finding 9), not a new finding here. A
failed Write a skill read shows the username-claim form (HOST-01).

### Use case 7: protect and recover the library

Steps: 8. Waits: 2 (the backup status read and the copy being taken).

Hand-offs: Personal settings → Backups (good), Backups → Admin → Backups and Move (good; the same component and the
fence link connect them), a copy → restore (good; the command or the Copies list is offered).

Where it breaks: an unavailable backup still claims a next run (BACKUP-01), the key warning's only action is **Check
destinations** (BACKUP-02), a failed first read is a dead end (BACKUP-03), and findings print raw lower-case severities
(BACKUP-04). Admin → Backups inherits the same two visual findings. Real off-site uploads and restores were not
exercised.

### Use case 8: catch up on what happened and what needs you

Steps: 8. Waits: 2 (the notification read and the activity read).

Hand-offs: bell → Notifications (good), Notifications → a linked session or decision (good), Notifications → Account →
Activity (works, but there is no onward link from Notifications; the person leaves through the account menu), Activity →
a kept Project run (good).

Where it breaks: a failed notification read makes the preference panel claim no kinds are available (NOTIF-01); a kept
run prints its start in a fixed British format (ACT-01); the launcher covers the newest notification's body on a phone
(SHELL-02). The missing Notifications-to-Activity link is friction rather than a dead end, because the use case names
the account route explicitly.

### Use case 9: run the installation: people, mail, backups and a published skill

Steps: 10. Waits: 2 (the admin status read and the outbox or backup run).

Hand-offs: Account → Instance administration (the link is present; checked in the built UI), Overview → Users → Email →
Backups → Move → Operator tokens (good; the tab row keeps context), Admin → Write a skill (works, but through the main
navigation or More, not from Admin), Write a skill → claim username → publish → Community (good; the page links to
Community).

Where it breaks: Admin → Users puts the whole single sign-on form above the people list (ADM-04); the first Admin read
failure is one raw line with no retry (ADM-02); Admin timestamps ignore the account format (ADM-01); a one-machine
installation reads "1 install locations" and "1 reports" (ADM-03); em dashes remain in select options (COPY-01); a
failed Write a skill read shows the claim form (HOST-01). Admin's 13 flat tabs also make the journey harder to scan
than the Account sections it sits beside (UNI-05).

## Overdrive ideas, not recommended for this pass

Collected from the three parts, with the cross-page ideas added here. None is a finding; each is a direction for a
later pass.

| Idea | Why it would help | Cost | Source |
| --- | --- | --- | --- |
| One shared failed-read state used by every routed page | Removes nine failure shapes and the risk of overwriting real data from a fallback form | M | UNI-01; SYNC-01, SKILL-01, BACKUP-03, ACCT-01, ADM-02, HOST-01, NOTIF-01 |
| One "return to work" strip on Home with the last chat, terminal and desk | Removes a trip through Sessions or Desks for the most common return | M; needs a per-account recent list and a clear empty state | entry part |
| One "what needs you" inbox that combines waiting sessions, machine attention and backup findings | Makes the bell mean the whole product, not just sessions | M; needs one read across areas and a shared ordering rule | UNI-03; machines part |
| One "needs attention" section across Machines, Sync and Backups | Makes the same state read the same everywhere | S once UNI-03 is agreed | machines part |
| A per-machine Sync link that opens that machine's row | Removes a scroll on large fleets | S; needs a row anchor on `/sync` | machines part |
| A "what changed on this machine" line on each machine card | Answers the first question after a sync | M; needs a bounded activity read | machines part |
| Live pane previews on the desk list | A desk card could show its tab and pane names without opening it | M; needs bounded session reads on the list | entry part |
| An explicit "Saved just now" line on the phone desk header | Removes the silent-autosave doubt | S; part of DESK-01 | entry part |
| A shared instance health strip above every Admin tab | Saves a trip to Overview when a tab fails or a job is late | M; needs a small read and a place in the page frame | factory part |
| A two-level Admin section nav on a desktop too | Makes thirteen tabs scannable; the phone already has a selector | S; changes navigation only | factory part; UNI-05 |
| A "what changed since your last visit" line at the top of Activity | Makes catching up a glance instead of a scan | M; needs a stored last-visit time | factory part |
| Show a notification's absolute time on hover or in the row | Relative ages alone cannot place a notice in a day | S; pass the account format through Notifications | factory part |
| A single "Your work" surface that spans Home, Factory, Sessions and Desks | Lets a solo operator see all work in one place | L; would change the information architecture | cross-page |
| A direct Notifications → Activity link | Makes catching up one journey instead of two doors | S; one link and one route check | cross-page |

## Coverage

Every page in scope is settled in the three part coverage registers. The combined register, with each page's
disposition, is in [README.md](README.md#coverage-register). This part adds no new page to the scope; it adds the
cross-page findings above.
