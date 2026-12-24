# UX review: the whole product

Date: 3 December 2026. Baseline: `09d5954c`.

This is the synthesis of a staged UX review of reet. The review is a critique, not a redesign: no product code changed,
and nothing in it adds a changelog fragment. The work is split into four parts, and this file is the entry point to
all of it.

## Summary

- **What was reviewed.** Every page in the product: the signed-out entry pages, Home, Sessions and the chat and
  terminal views, Desks, Machines and adding a machine, Sync, Skills, Library, Factory and Pathways, Gaffer, Activity,
  Notifications, every Account section, all thirteen Admin tabs, Backups, Write a skill, Community, the account menu,
  the global navigation, dialogs, toasts and the not-found page. The review stage also swept the supporting surfaces
  the three parts did not list: Prompts, Setups, Lists (including a shared list and a public link), Usage and Cline
  usage, Skill insights, Teams & organisations, Support and a support ticket, and the MCP access consent page.
- **How.** The product was built and served from `web/`, then driven with Playwright and the existing
  `web/tests/helpers/workspace.mjs` fixtures. Every page was seen at 1440 px and 390 px, in light and dark, with
  realistic data, with empty or first-run data where it exists, and with a forced failed read where the page has one.
  The matrices are in the three area reports.
- **Findings.** 35 in total: 24 minor and 11 polish; no critical and no major. Five are cross-page findings that exist
  only because two areas were compared (UNI-01 to UNI-05). The other 30 are page findings in the three area reports.
- **Prior audits.** `UI_AUDIT.md` (Machines), `docs/desk-terminal-ux-audit.md` and
  `docs/design/agents-home/fidelity-audit-1.md` were rechecked id by id. Fixed items are not repeated; still-open items
  are named by their original id in [Prior audits](#prior-audits).
- **Limitation.** The API, terminal, chat stream, Gaffer provider, mail server and backup destination were stubbed. No
  live controller, machine, provider, mail server, off-site destination or identity provider was contacted. Real
  planning, stage sessions, mail sends, backup runs, SSO linking and a controller move are therefore unverified. Use
  case 4's plan, delivery-review and merge internals were read from source and the existing suites, not driven.
  Screen-reader output and motion beyond the static layouts were not tested.

The report set:

| File | What it holds |
| --- | --- |
| [entry-home-sessions.md](entry-home-sessions.md) | Entry, Home, Sessions and Desks; use cases 1, 2 and 3. |
| [machines-sync-skills.md](machines-sync-skills.md) | Machines, adding a machine, Sync, Skills, Library and Backups; use case 1 from the machine side, and 5, 6 and 7. |
| [factory-gaffer-admin.md](factory-gaffer-admin.md) | Factory, Pathways, Gaffer, Activity, Notifications, Account, Admin, Hosting, Community and not found; use cases 4, 8 and 9. |
| [uniformity.md](uniformity.md) | Cross-page decisions, use cases 1 to 9 across boundaries, cross-page findings and the overdrive ideas. |
| `shots/` | Only the screenshots a finding cites, at deviceScaleFactor 1. |

## Delivery check

How the delivery-review criteria are met. The commands and the re-sweep are recorded in
[UX-REVIEW-5](../../handoffs/log/UX-REVIEW-5.md).

| Criterion | Where it is met |
| --- | --- |
| 1. Only this folder and a handoff entry change | The staged work touches `docs/design/ux-review/` and the staged parts' entries in `docs/handoffs/log/` only. No product, test or changelog file is changed by the review. |
| 2. Every page in scope is a finding or reviewed | The [Coverage register](#coverage-register) names every surface, with a finding id or "Reviewed, no findings". The supporting surfaces the first pass did not list are in the register and were swept in the review stage. |
| 3. Nine use cases with a step count and where they break | Each part walks the use cases it owns (1-3 in [entry-home-sessions.md](entry-home-sessions.md), 5-7 in [machines-sync-skills.md](machines-sync-skills.md), 4, 8 and 9 in [factory-gaffer-admin.md](factory-gaffer-admin.md)), and [uniformity.md](uniformity.md#use-cases-across-page-boundaries) re-walks all nine across the hand-offs. Every walk states **Steps** and **Where it breaks**. |
| 4. Every finding has the six fields | All 35 finding records carry a severity, a size, a page or pages, evidence with `file:line` and a screenshot where the finding is visual, and a fix brief. The review stage checked the 35 records by script. |
| 5. Top ten, vocabulary and index | [Top ten](#top-ten), [Vocabulary](#vocabulary) (one term to keep per concept) and the [Index of all findings](#index-of-all-findings) are in this file. |
| 6. Earlier audits marked open or fixed | [Prior audits](#prior-audits) settles every earlier id as fixed, still open, partly fixed or superseded; none is repeated as a new finding. |
| 7. Light and dark at 390 and 1440 | Each part's **Matrix walked** table records both themes at both widths. The review stage rebuilt the client and re-swept every routed page at the four cells; no page overflowed and no page raised an uncaught error. |

## Top ten

Ranked by reach and harm together. Every item is minor or polish by severity; reach is why these ten are first.

| Rank | Id | Finding | Page | Size |
| --- | --- | --- | --- | --- |
| 1 | [UNI-01](uniformity.md#uni-01-a-failed-first-read-has-nine-different-shapes) | A failed first read has nine different shapes across the product | Every routed page | M |
| 2 | [SHELL-02](entry-home-sessions.md#shell-02-the-gaffer-launcher-sits-on-top-of-page-content) | The floating Gaffer launcher sits over links, cards and controls | Home, Sessions, chat, Factory, Notifications | M |
| 3 | [ADM-04](factory-gaffer-admin.md#adm-04-admin--users-puts-the-people-list-below-the-whole-single-sign-on-form) | Admin → Users puts the whole single sign-on form above the people list | Admin → Users | S |
| 4 | [UNI-03](uniformity.md#uni-03-two-states-are-named-four-ways-across-areas) | Two states are named four ways: Waiting for you, Needs you, Needs a look, Needs attention | Home, bell, Sessions, Desks, Machines, Sync, Backups | S |
| 5 | [HOST-01](factory-gaffer-admin.md#host-01-a-failed-write-a-skill-read-shows-the-username-claim-form) | A failed Write a skill read falls into the username-claim form | Write a skill | S |
| 6 | [ACCT-01](factory-gaffer-admin.md#acct-01-a-failed-profile-read-leaves-an-editable-form-of-fallback-values) | A failed Profile read leaves an editable form of fallback values with Save enabled | Account → Profile | S |
| 7 | [NOTIF-01](factory-gaffer-admin.md#notif-01-a-failed-notification-read-claims-there-are-no-notification-kinds) | A failed notification read claims there are no notification kinds | Notifications | S |
| 8 | [SKILL-02](machines-sync-skills.md#skill-02-a-phone-hides-the-activearchive-rule-and-the-action-names) | A phone hides the Active/Archive rule and the row action names | Skills | S |
| 9 | [DESK-02](entry-home-sessions.md#desk-02-an-open-desk-on-a-phone-has-no-way-back-to-the-desk-list) | An open desk on a phone has no way back to the desk list | Open desk | S |
| 10 | [BACKUP-02](machines-sync-skills.md#backup-02-the-key-warning-offers-check-destinations) | The key warning's only action is Check destinations | Backups | S |

## Vocabulary

One term per concept. The full reasoning and the divergence decisions are in
[uniformity.md](uniformity.md#where-the-same-job-is-solved-differently). This table is the naming rule for the next
pass; it changes no copy by itself.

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

## Index of all findings

Severity is critical, major, minor, polish or overdrive. Size is S, M or L. There are no critical, major or overdrive
findings. The 30 page findings are in the three area reports; the five UNI findings are in
[uniformity.md](uniformity.md).

| Id | Severity | Size | Page or surface | Use case | Report |
| --- | --- | --- | --- | --- | --- |
| [ENTRY-01](entry-home-sessions.md#entry-01-owner-setup-and-ordinary-sign-up-share-one-heading) | polish | S | Owner setup and create account | 1, 2 | entry |
| [SHELL-01](entry-home-sessions.md#shell-01-the-load-error-frame-escapes-the-page) | minor | S | Every routed page on a failed read | 1, 3 | entry |
| [SHELL-02](entry-home-sessions.md#shell-02-the-gaffer-launcher-sits-on-top-of-page-content) | minor | M | Home, Sessions, chat; also Factory and Notifications | 3, 4, 8 | entry |
| [SHELL-03](entry-home-sessions.md#shell-03-one-attention-concept-has-two-names-one-ended-state-has-three) | minor | M | Home, Sessions, Desks, bell | 2, 3 | entry |
| [HOME-01](entry-home-sessions.md#home-01-horizontal-control-strips-hide-their-last-option-at-390) | minor | S | Home board strip and Sessions chips | 3 | entry |
| [HOME-02](entry-home-sessions.md#home-02-two-stacked-view-controls-with-overlapping-names) | minor | M | Home | 3 | entry |
| [HOME-03](entry-home-sessions.md#home-03-the-empty-waiting-state-is-said-three-times) | polish | S | Home | 1 | entry |
| [SESS-01](entry-home-sessions.md#sess-01-a-phone-focus-title-truncates-to-about-ten-characters) | minor | S | Session chat, phone focus | 3 | entry |
| [DESK-01](entry-home-sessions.md#desk-01-the-desk-save-state-disappears-on-a-phone) | minor | S | Open desk, phone | 3 | entry |
| [DESK-02](entry-home-sessions.md#desk-02-an-open-desk-on-a-phone-has-no-way-back-to-the-desk-list) | minor | S | Open desk, phone | 3 | entry |
| [DESK-03](entry-home-sessions.md#desk-03-the-disabled-template-control-explains-itself-only-on-hover) | polish | S | Desks list | 3 | entry |
| [MACH-01](machines-sync-skills.md#mach-01-the-machines-toolbar-wraps-into-an-uneven-three-action-stack-at-390) | polish | S | Machines, phone | 1 | machines |
| [MACH-02](machines-sync-skills.md#mach-02-compare--sync-survives-on-the-two-commands-links) | minor | S | Commands and step-by-step setup | 5 | machines |
| [MACH-03](machines-sync-skills.md#mach-03-private-copy-revision-dates-ignore-the-account-date-format) | polish | S | Import a machine skill | 6 | machines |
| [SYNC-01](machines-sync-skills.md#sync-01-a-failed-sync-read-has-no-retry) | minor | S | Sync, failed read | 5 | machines |
| [SKILL-01](machines-sync-skills.md#skill-01-a-failed-skills-read-leaves-an-empty-panel-with-no-retry) | minor | S | Skills, failed read | 6 | machines |
| [SKILL-02](machines-sync-skills.md#skill-02-a-phone-hides-the-activearchive-rule-and-the-action-names) | minor | S | Skills, phone | 6 | machines |
| [BACKUP-01](machines-sync-skills.md#backup-01-an-unavailable-backup-still-claims-a-next-run) | minor | S | Backups, unavailable | 7 | machines |
| [BACKUP-02](machines-sync-skills.md#backup-02-the-key-warning-offers-check-destinations) | minor | S | Backups, findings | 7 | machines |
| [BACKUP-03](machines-sync-skills.md#backup-03-a-failed-backups-read-is-a-dead-end) | minor | S | Backups, failed read | 7 | machines |
| [BACKUP-04](machines-sync-skills.md#backup-04-findings-print-raw-lower-case-severities) | polish | S | Backups, findings | 7 | machines |
| [ADM-04](factory-gaffer-admin.md#adm-04-admin--users-puts-the-people-list-below-the-whole-single-sign-on-form) | minor | S | Admin → Users | 9 | factory |
| [HOST-01](factory-gaffer-admin.md#host-01-a-failed-write-a-skill-read-shows-the-username-claim-form) | minor | S | Write a skill, failed read | 9 | factory |
| [ACCT-01](factory-gaffer-admin.md#acct-01-a-failed-profile-read-leaves-an-editable-form-of-fallback-values) | minor | S | Account → Profile, failed read | 9 | factory |
| [ADM-02](factory-gaffer-admin.md#adm-02-admins-first-read-failure-is-one-raw-line-and-no-retry) | minor | S | Every Admin tab, failed read | 9 | factory |
| [NOTIF-01](factory-gaffer-admin.md#notif-01-a-failed-notification-read-claims-there-are-no-notification-kinds) | minor | S | Notifications, failed read | 8 | factory |
| [ADM-01](factory-gaffer-admin.md#adm-01-admin-and-gaffer-crew-timestamps-ignore-the-accounts-date-order-and-time-zone) | minor | S | Admin tabs and Gaffer crew | 9 | factory |
| [ACT-01](factory-gaffer-admin.md#act-01-a-kept-project-run-prints-its-start-in-a-fixed-british-format) | polish | S | Account → Activity | 8 | factory |
| [ADM-03](factory-gaffer-admin.md#adm-03-environments-counts-say-1-install-locations-and-1-reports) | polish | S | Admin → Environments | 9 | factory |
| [COPY-01](factory-gaffer-admin.md#copy-01-em-dashes-remain-in-select-options-on-account-and-admin) | polish | S | Account and Admin select options | 9 | factory |
| [UNI-01](uniformity.md#uni-01-a-failed-first-read-has-nine-different-shapes) | minor | M | Every routed page on a failed read | 1, 3, 5, 6, 7, 8, 9 | uniformity |
| [UNI-02](uniformity.md#uni-02-the-account-date-and-time-preference-stops-at-some-page-boundaries) | minor | M | Admin, import history, crew, Activity | 6, 8, 9 | uniformity |
| [UNI-03](uniformity.md#uni-03-two-states-are-named-four-ways-across-areas) | minor | S | Home, bell, Sessions, Desks, Machines, Sync, Backups | 2, 3, 5, 8 | uniformity |
| [UNI-04](uniformity.md#uni-04-recovery-verbs-multiply-across-areas) | polish | S | Failed-read and reconnect states across the product | 1, 3, 5, 6, 7, 9 | uniformity |
| [UNI-05](uniformity.md#uni-05-account-and-admin-solve-section-navigation-differently) | polish | M | Admin section navigation | 9 | uniformity |

## Prior audits

Each earlier audit is settled by its original id. Fixed items are not repeated as new findings; still-open items are
named below and owned where the part report says.

### `docs/ux-review.md`

| Finding | Status in this review |
| --- | --- |
| 1. Dead components | **Fixed.** `ControlRoom`, `MachineComparison`, `TrendSparkline` and `LoadingBoundary` are not in the current tree. |
| 2. Sessions renamed to browser sign-in | **Fixed.** Account → Sign-ins is the label and `/account/sessions` is the unchanged route. |
| 3. Sync named consistently | **Partly fixed.** The page says Sync, but the two Commands links still say "Compare & sync" (MACH-02). |
| 4. Setups name | **Fixed.** The page and its panel say Setups. |
| 5. Two settings pages ignored the account date format | **Partly fixed.** The pages it named use `formatWhen`; the same class remains on Admin (ADM-01), the import history (MACH-03) and Activity (ACT-01), now joined as UNI-02. |
| 6. Several Sync entry points | **Fixed (moot).** The old sync controls are gone. |
| 7. Bell and Home waiting list duplicate state | Kept by decision; not re-reported as a finding. |
| 8. Home fleet cards duplicate state | Kept by decision; not re-reported as a finding. |
| 9. Skills and Library both list skills | **Still open** product question; not a new finding. |

### `UI_AUDIT.md` (Machines)

| Ids | Status |
| --- | --- |
| C1-C5 | Fixed. |
| H1-H3, H5-H11 | Fixed. |
| H4 (Open terminal is still not the card's filled primary) | Still open. |
| N1-N3, N5-N8 | Fixed. |
| N4 (the overflow menu still lacks arrow-key roving) | Still open. |

The "Status, 2 November 2026" note at the foot of `UI_AUDIT.md` listed N1, N7, N8 and H10 as open; all four are fixed
on the current tree.

### `docs/desk-terminal-ux-audit.md`

- W-001 to W-004 and W-006 to W-010 remain open. W-005 is partly implemented: live search counts matches and shows
  `n / total`, but regex search is absent.
- Q-1 to Q-6 remain open product questions.
- C-017 to C-021, C-035 and C-036 remain "not found in repo".

### `docs/design/agents-home/fidelity-audit-1.md`

- X4, F2, F3, F6, R1, X1, X2 and S1-S6 are fixed in the current Home and shell (line-height 1.3, the missing
  tokens, the 28 px bar gap, the 326 px search, 14 px tabs with a full-width underline, the 36 px avatar and the bell
  that shows no badge at zero).
- X3 is partly fixed: the shell and tabs use 15 px at tablet and phone widths, but the root size is still 14 px.
- F1 (visible online/offline after the machine name), F4 (CPU on a separate row), F5 (no checked age on the fleet
  strip), F9 (an idle machine's CPU bar is still green) and F10 (the Add-a-machine tile is still 150 px) remain open.
- F7 and F8 measured the old fleet card and are superseded by the rebuilt fleet strip.
- I1-I7, N1-N3, L1-L2, T1-T10, P1-P9, R2-R12 and H1-H9 are superseded by the current Home, session screen or
  cross-page work, or are not present in the current product.

## Coverage register

Every surface in scope is either a finding above or reviewed with no findings. The evidence for each row's walk is in
the part report named at the top of this file, except the supporting-page rows at the foot, which were swept in the
review stage (see [UX-REVIEW-5](../../handoffs/log/UX-REVIEW-5.md)); their populated states were also exercised by the
existing `lists`, `setups`, `spaces`, `usage`, `inbox` and `skill-buddy` browser suites.

| Surface | Disposition |
| --- | --- |
| Sign in, including the SSO-folded password form | Reviewed, no findings. |
| Request invite | Reviewed, no findings. |
| Create account | ENTRY-01. |
| Owner setup | ENTRY-01. |
| Join | Reviewed, no findings beyond the role term in the vocabulary. |
| Reset | Reviewed, no findings. |
| Welcome redirect | Reviewed, no findings. |
| Token sign in | Reviewed, no findings. |
| Home with data | HOME-02, HOME-03, SHELL-02, SHELL-03. |
| Home first run and empty | HOME-03. |
| Home launch and plan dialogs | Reviewed, no findings. |
| Project rail | Reviewed, no findings. |
| Sessions list | HOME-01, SHELL-02, SHELL-03. |
| Session chat | SESS-01, SHELL-02. |
| Session terminal | SHELL-02. |
| Session context and details | Reviewed, no findings. |
| Desks list | DESK-03, SHELL-03. |
| Open desk | DESK-01, DESK-02. |
| Account menu | Reviewed, no findings. |
| Top tabs, bottom tabs and More | Reviewed, no findings beyond the vocabulary. |
| FenceStrip and page headers | Reviewed, no findings. |
| Dialogs (launch, plan, command, settings, import, outcome, pathway, add machine) | Reviewed in their part; findings are named on the owning page. |
| Toasts and notices (save, Undo, copy) | Reviewed across the flows, no findings. |
| Load-error frame | SHELL-01, UNI-01. |
| Machines, populated fleet | MACH-01. |
| Machines, focused (`?machine=`) | Reviewed, no findings. |
| Machines, empty | Reviewed, no findings. |
| Machines, failed read | SHELL-01, UNI-01. |
| Add a machine | Reviewed, no findings. |
| Machine Commands | MACH-02. |
| Machine Settings | Reviewed, no findings. |
| Import a machine skill | MACH-03. |
| Sync, populated | Reviewed, no findings. |
| Sync, empty | Reviewed, no findings. |
| Sync, failed read | SYNC-01, UNI-01. |
| Skills, populated and empty | SKILL-02. |
| Skills, failed read | SKILL-01, UNI-01. |
| Library | Reviewed, no findings. |
| Backups, populated | BACKUP-02, BACKUP-04. |
| Backups, unavailable | BACKUP-01. |
| Backups, failed read | BACKUP-03, UNI-01. |
| Account nav as met on Backups | Reviewed, no findings. |
| Factory list and detail | SHELL-02 on a phone; otherwise reviewed. |
| Factory outcome dialog | Reviewed, no findings. |
| Pathways list | Reviewed, no findings. |
| Pathway editor | Reviewed, no findings. |
| Gaffer launcher and chat | SHELL-02; otherwise reviewed. |
| Gaffer AI settings and crew | ADM-01 for the crew date; otherwise reviewed. |
| Gaffer goal and floor review | Reviewed, no findings. |
| Gaffer history, context and worker messages | Reviewed, no findings. |
| Activity and kept Project runs | ACT-01, UNI-02. |
| Notifications | NOTIF-01, UNI-01. |
| Account Profile | ACCT-01, COPY-01, UNI-01. |
| Account Agents | COPY-01. |
| Account Gaffer AI | ADM-01 for the crew date; otherwise reviewed. |
| Account Password | Reviewed, no findings. |
| Account Single sign-on | ADM-01 for the linked date; otherwise reviewed. |
| Account Sign-ins | Reviewed, no findings. |
| Account API tokens | Reviewed, no findings. |
| Account MCP access | Reviewed, no findings beyond the term in the vocabulary. |
| Account Maintenance | Reviewed, no findings. |
| Account Backups, Machines and Sync | Reviewed by the machines part; referenced, not re-reported. |
| Admin Overview | ADM-01, ADM-02. |
| Admin Environments | ADM-01, ADM-03. |
| Admin System skills | COPY-01. |
| Admin Users | ADM-04, ADM-01. |
| Admin Team usage | Reviewed, no findings. |
| Admin Support | COPY-01. |
| Admin Notifications | Reviewed, no findings. |
| Admin Email | ADM-01, COPY-01. |
| Admin Backups | BACKUP-02 and BACKUP-04 inherited from the machines part. |
| Admin Move | Reviewed, no findings. |
| Admin Operator tokens | ADM-01. |
| Admin Instance settings | Reviewed, no findings. |
| Admin Activity | Reviewed, no findings. |
| Admin section navigation | UNI-05. |
| Write a skill, empty | Reviewed, no findings. |
| Write a skill, populated | Reviewed, no findings. |
| Write a skill, failed read | HOST-01, UNI-01. |
| Community, lists and skills | Reviewed, no findings. |
| Community, empty and failed read | Reviewed, no findings. |
| Prompt library | Reviewed, no findings. Empty, search and insert-into-a-session states. |
| Setups | Reviewed, no findings. List, count, search, selection and phone layout. |
| Your lists | Reviewed, no findings. Scope chips, search, empty result and saved layout. |
| A shared list and a public link | Reviewed, no findings. Rows, counts, missing-list and phone layout. |
| Usage, with Cline usage (now part of it) | Reviewed, no findings. Agent blocks, plan windows, period switch, empty and failed read. |
| Skill insights | Reviewed, no findings. Recommendations, empty and phone layout. |
| Teams & organisations | Reviewed, no findings. Scope counts, folded management and create form. |
| Support and a support ticket | Reviewed, no findings. Queue, filters, conversation and notes. |
| MCP access consent | Reviewed, no findings. Consent details and the allow/deny choice. |
| Not found | Reviewed, no findings. |
