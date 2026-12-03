# UX terms and patterns: working list

Started by the entry, Home, Sessions and Desks part of the UX review on 3 December 2026. This is a shared working list:
later parts should add rows for their pages rather than rewrite the ones here. Where a term conflicts, the last column
names the one word this review recommends keeping; that is a recommendation for the top-ten and vocabulary work, not a
change made in this pass.

## Terms

| Term or variant | Where seen | What it means or conflicts with | One name to keep |
| --- | --- | --- | --- |
| workspace | sign in, token sign-in, "Open your workspace", session sidebars | The signed-in product as a whole | workspace |
| installation / instance | entry cards ("Your Reet installation"), setup, admin | The server a person has self-hosted | installation |
| owner / admin / member / viewer | setup, join role, account menu, admin | Account roles | keep each role's own name, but capitalise it in UI copy |
| member | join: "Role: member" | Raw lower-case role from the invite | Member |
| sign in / log in | entry, account | Same action; "sign in" is used consistently | sign in |
| create account / create your account | sign-up, owner setup | Same heading for two different accounts | Create your account (member); Create the owner account (setup) |
| open your workspace | token sign-in button | The token-mode form of sign in | Open the workspace |
| request an invite / ask your admin | sign in when self-service is off | Two ways to ask for an account | Request an invite |
| join / join the workspace | invite acceptance | Accepting an invitation | Join the workspace |
| reset / choose a new password | reset page | Resetting a forgotten password | Choose a new password |
| welcome | `/welcome`, redirects to Home | Old entry address | Home |
| Home | top tab, page heading, footer link | The signed-in landing page | Home |
| Continue working | Home view switch | The session list view of Home | Continue working (but see HOME-02) |
| Planning board / Board | Home view switch and board view strip | Two names for the same board surface | Board |
| Backlog / Active / Finished | board view strip | Board stages | keep, but see the Finished conflict below |
| Waiting for you | Home heading, bell title, session pill | A person is needed | Waiting for you |
| Needs you / needs you | Sessions filter, bell aria, desk chips, session rows | The same attention state as Waiting for you | Waiting for you |
| Finished | board and Sessions chips | A session that has ended | Finished |
| Exited 0 / Exited 1 | session row detail | The exit code under an ended session | keep as detail under Finished |
| Ended | Sessions chip set, "No sessions yet" copy | Another name for a finished session | Finished |
| Running / Working / Active | Sessions filter, row states, board stage | Live work; Active is also a board stage | Running for a session; Active only for the board stage |
| last known | offline session status | A figure that is not live | last known |
| Reconnecting / Connection lost | terminal and desk panes | Trying to reach a machine again | Reconnecting |
| Ready / Ready for a job | chat status card | The agent is idle and can take another instruction | Ready |
| session / agent session / chat / terminal / TUI | Sessions, session header, view switch | One session can be a chat or a terminal, and some agents have a TUI | session; chat and terminal only for the view |
| Your sessions | session sidebar | The sessions open in this workspace | Your sessions |
| session navigation | session sidebar aria-label | The sidebar itself | Sessions |
| Projects / project / folder project | Home rail, Sessions sidebar, dialogs | A folder on a machine, optionally a repository | project |
| Manage projects / Add a project / Add | rail and sessions sidebar | Entry points to project management | Add a project |
| desk | Desks tab, desk header, docs | A saved set of terminals | desk |
| tabs / panes / shells | desk header and desk screen | A desk holds tabs; a tab holds panes; a pane may hold a shell | tabs, panes and shells as structural nouns |
| Type in all panes | desk toolbar | Send one input to every live pane | Type in all panes |
| Layout / presets / zoom | desk toolbar | Arranging panes | Layout |
| saved / Saving… / Not saved yet / last change not saved | desk header | Autosave state | saved (and its three failure words) |
| From a template / template | Desks list | A desk copied as a starting point | template |
| New session / New desk / New / Start an agent session | Home, Sessions, Desks | Creating work | New session for sessions; New desk for desks |
| Plan a session / Plan your next move / Add to backlog | Home, planning dialog | Capturing a session idea before starting it | Plan a session |
| prompt / brief / job | planning and launch dialogs | The instruction given to an agent | prompt |
| skill / skills / library | navigation, session composer, Home waiting entries | Portable instructions installed on machines | skill |
| machine / host / fleet | Home, Sessions, Machines, status copy | A connected computer | machine |
| agent / tool / model / effort | launch dialog, session rows | The program, its model and its thinking effort | agent; model and effort as properties |
| Gaffer | launcher, session header, Factory, setup | The mascot and the structured-agent feature | Gaffer |
| Factory / outcome / pipeline / pathway | navigation, Home, Factory | Goal-to-merge work and its stages | Factory for the area; outcome and pipeline as named |
| notification / unread / bell | account menu, bell | Counts of things needing attention | notification |
| Documentation / Docs | public header and footer | Link to the docs site | Documentation |
| More | top and bottom navigation | The secondary navigation sheet | More |
| FenceStrip | admin pages, shell | The operator fence at the top of an admin page | FenceStrip (internal name; not shown as a word) |

## Patterns

| Pattern | Where seen | Notes for later parts |
| --- | --- | --- |
| Primary action at the top right | Home "New session", Sessions "New", Desks "New desk", account pages | Consistent. On phones the same action moves under the page heading. |
| Section heading with a live count | Home, Sessions groups, Desks "Waiting for you", board stages | Counts are useful but repeat: Home says the waiting count in the header, the section head and the empty line (HOME-03). |
| Two levels of view control | Home's Continue/Planning switch then the Board/Backlog/Active/Finished strip | Reads as two tab bars; see HOME-02. |
| Horizontal chip or tab strips with hidden scrollbars | Home board strip, Sessions status chips, session view switch, desk tabs | The last option is clipped at 390 with no fade or scroll cue (HOME-01). |
| Empty state with a next action | Home, Sessions, Desks, Sync, Setups | Usually one clear action. Home sometimes offers two or three (start, plan, add a machine). |
| First-run guide inside Home | Home when a machine is connected and no session has replied | Optional and dismissible; it is not a separate onboarding page. |
| Persistent project rail | Home left column; collapses off at phone widths | The phone gets a "Projects: all" filter instead. |
| Fixed bottom tab bar | Phone widths on all signed-in pages except an open session or desk | Hidden for focus and desk screens, which use the compact top bar instead. |
| Compact top bar | Open session, open desk, keyboard-up states | Keeps the logo, Jump, bell, More and account; the ordinary tabs disappear. |
| Account avatar circle | Top right on signed-in pages | Opens personal settings, instance admin, theme, notifications and sign out. |
| Floating Gaffer launcher | Bottom right on signed-in pages except an open desk | Covers page content and controls; see SHELL-02. |
| Fixed reconnect card with Retry now | Terminal, desk pane | Keeps the shell and says input was not replayed. |
| `title`-only explanation on a disabled control | "From a template", disabled desk actions | Unavailable on touch; see DESK-03. |
| Count and state repeated in heading, chip and row | Home, Sessions, desk list | Useful for scanning, but check the empty case does not say the same thing three times. |
| Server-formatted dates and times | Home, Sessions, Desks, account | Uses the account's time zone and date format; no bare `toLocaleDateString` on these pages. |
| Product marks ✓ ! ✕ · … | session rows, status pills, desk reconnects | Used for state, not decoration. |
| 44 px touch targets on coarse pointers | navigation, account menu, focus buttons, desk toolbar | Confirmed at 390 with a coarse pointer. |
| Light and dark from tokens | every page reviewed | No literal colour appeared in the surfaces under review; both themes were checked. |
| Unframed load-error card | every routed page on a failed first read | Escapes the page padding and offers only Reload (SHELL-01). |

## Conflicts to settle in the vocabulary table

1. Attention: "Waiting for you", "Needs you" and "needs you" are the same state.
2. An ended session: "Finished", "Exited" and "Ended" overlap.
3. The board: "Planning board" and "Board" are the same surface.
4. Owner setup and member sign-up share "Create your account".
5. The raw invite role is lower case while the rest of the product capitalises roles.

## Additions from later parts

Append rows here, one line each, naming the part that saw them.

## Additions from the Machines, Sync, Skills, Library and Backups part

The rows below were met while walking Machines, adding a machine, Sync, Skills, Library and Backups. They extend the
lists above rather than replacing them.

### Terms

| Term or variant | Where seen | What it means or conflicts with | One name to keep |
| --- | --- | --- | --- |
| machine / host / fleet | Machines heading, card title, Add a machine, Sync rows | A connected computer; `host` is the machine's name | machine (the host is its name) |
| install location / agent report / group | machine card "Agents on this machine", Settings, Advanced maintenance | One agent's reported skill folder on one machine | install location |
| report / scan / last report | machine card meta, Sync activity, Advanced maintenance | What a machine last told the controller about its files | report (and "last report") |
| Add a machine / Connect a machine | Machines primary, legacy token-mode button | Same idea; Add a machine opens the guided dialog, Connect a machine is the old manual path | Add a machine |
| set up a machine by hand / step-by-step setup | Machines empty state, dialog link | The manual four-step alternative to Add a machine | Set up a machine by hand |
| enrolment code / enrol / Enrol again | Add a machine step 3, legacy-token note, Commands | The one-use code that gives a machine its own key | enrolment code; enrol (British spelling) |
| needs attention / needs a look | fleet status filter and count, Sync heading, Backups findings | The same "a person is needed" state | Needs attention |
| offline / Sync agent offline / Machine offline | card meta, card status, Sync row | A machine that is not reporting just now | Offline |
| in sync / Skills in sync / Everything is in sync | card status, Sync row, Sync heading | A machine follows the library | In sync |
| Skill sync not confirmed | card status with no reconcile report | Unknown, not healthy | Skill sync not confirmed |
| Active / Archived / Parked | Skills tabs, Library statuses, Skills upgrade notice | The library selection states; Parked is legacy and is being folded into Archived | Active and Archived (Parked only in the upgrade notice) |
| Library / Skills | top nav, More, page titles | Library is every owned item including prompts; Skills is the skill list with what the machines keep | keep both, and define Library as the wider list |
| Import a machine skill / private copies | Machines import button, import dialog | Bringing one machine's skill into reet as a private copy | Import a machine skill |
| copy / backup / run / destination / retention | Backups overview, Copies, Destinations, Runs | A copy is one archive; a run is one attempt at making one; a destination is an off-site place; retention is how many are kept | copy, run, destination, retention |
| back up / take a copy | Backups primary, status copy | The action and the result | Back up (verb); copy (noun) |

### Patterns

| Pattern | Where seen | Notes for later parts |
| --- | --- | --- |
| Fleet card with one status line and a "View sync status" link | Machines | Colour appears only when a person is needed; healthy cards stay calm. |
| Card actions with an overflow menu | Machines | Open terminal and Start an agent stay visible; Commands, Settings and Manage library skills live in the ⋮ menu, which also opens on right-click. |
| Add a machine dialog with three numbered steps and a live status block | Machines, `#add-machine` | The watch backs off and caps, the footer keeps "I've run it, check again", and the step-by-step path is a link inside the dialog. |
| Page toolbar that wraps to a second and third row | Machines at 390 | Add a machine and Import share a row; Refresh status stretches alone below (MACH-01). |
| One sentence heading per fleet | Sync | The H1 says the state ("1 machine needs a look."), the lede says the rule, the rows carry the detail. |
| Per-machine switch with a visible word | Sync | Each row has a `role="switch"` labelled "Sync on" or "Paused", 44 px on coarse pointers. |
| Attention first, then host | Machines fleet, Sync rows | The machine that needs something is first, healthy machines follow in host order. |
| Skills phone row | Skills at 390 | Name, heart and two 44 px icon actions on one line; source and description hidden (SKILL-02 records the lost rule). |
| Status as a select per item | Library | One select per item, with a version sent on change and a conflict message that refreshes the list; the chips above are filters, not actions. |
| Collections with counted tabs | Backups | Overview/Copies/Destinations/Schedule/Runs carry counts; the tabs wrap to two rows at 390 without a scroller. |
| Findings block with one action | Backups | The block's action must match the finding; today it is always Check destinations (BACKUP-02). |
| Raw severity chips | Backups | Lower-case `warning` and `error` are printed as chips rather than the product's marks (BACKUP-04). |
| Failed first read with no retry | Sync, Skills, Backups | Library and Machines offer a retry; these three do not (SYNC-01, SKILL-01, BACKUP-03). |
| Account-formatted dates, with one exception | Machines, Sync, Skills, Backups | Visible absolute timestamps use `formatWhen`; relative labels use `agoLabel` / `ago`. The private-copy revision list still prints a locale date and time (MACH-03). |
| Enrolment watch stages | Add a machine | Idle, waiting, connected, first scan, syncing, ready, already here and sync issue each have a dot, a label and a detail; nothing is claimed before the machines have been read. |

### Conflicts to settle in the vocabulary table, from this part

6. Attention on machines: "needs attention" (fleet filter, count and Backups) and "needs a look" (Sync heading) are
   the same state. Keep **Needs attention**.
7. A machine's state: "Offline", "Sync agent offline" and "Machine offline" describe the same fact. Keep **Offline**
   as the state word, with "sync agent" only when the agent itself is the subject.
8. The old sync name: "Compare & sync" survives on two commands links while the page is Sync everywhere else. Keep
   **Sync** (MACH-02).

## Additions from the Factory, Gaffer, Activity, Notifications, Account, Admin, Hosting and Community part

The rows below were met while walking those pages. They extend the lists above rather than replacing them.

### Terms

| Term or variant | Where seen | What it means or conflicts with | One name to keep |
| --- | --- | --- | --- |
| outcome / goal / plan | Factory list, New Factory outcome, Gaffer goals | An outcome is the Factory's unit of work; a goal is what Gaffer follows on a session; a plan is Gaffer's proposed pipelines | outcome for Factory work; goal only for what Gaffer follows; plan for the proposal |
| pipeline / stage / step | Factory list and detail, Add pipelines, outcomes | A pipeline is one line of work inside an outcome; a stage is one step in that line | pipeline and stage |
| pathway | Pathways list and editor | A person's saved, reusable line of stages, offered when work starts | pathway |
| Factory / factory | top nav, headings, copy | The area, always capitalised in the product's own voice | Factory |
| Gaffer / Gaffer AI / Your Gaffer settings | launcher, chat, Account | The mascot and the structured-agent feature; Gaffer AI is the settings page | Gaffer; Gaffer AI only for the settings page |
| crew / tier / heavy, standard, light | Gaffer AI settings, Factory plan | The account's saved agent and model choice for each kind of stage | crew; tier with the three names |
| approval / delivery review / merge | Factory detail, decisions | Delivery review checks an agent's work against the criteria; the merge approval is the person's separate decision | delivery review, then merge approval |
| worker / stage agent / session | Gaffer chat, Factory stages | The agent doing a stage; the session is where it runs | session for the running place; agent for who runs |
| Activity / change / event / area | Account Activity, Admin Activity | One recorded change, grouped by area and day | Activity for the page; change in sentences; area for the filter |
| notification / unread / notification kind | Notifications, bell, Admin defaults | A notice in the centre; a kind is the category a person can switch | notification; notification kind |
| notification defaults / What you hear about | Admin Notifications, personal Notifications | Instance defaults versus the person's own choices | notification defaults for the instance; What you hear about for the person |
| Personal settings / Account | account menu, page eyebrow, route | The person's own settings area | Personal settings |
| Instance administration / Admin / Instance settings | page eyebrow, footer and menu, Admin tab | The operator area, its short menu name, and the tab for its settings | Instance administration for the area; Instance settings for the tab; Admin only as the footer shorthand |
| staff / owner / admin / member / viewer | Admin defaults, Users, roles | The people who run the instance versus the four account roles | staff for the audience; keep each role name |
| Environments / scanned machines / install location / server heartbeat | Admin → Environments | The tab, the host groups inside it, one agent's reported skill folder, and the controller's own reports | Environments for the tab; machine, install location and server heartbeat in copy |
| operator token | Admin → Operator tokens | A token for whoever looks after the controller, narrower than an admin account | operator token |
| single sign-on / identity provider | Admin Users, Account Single sign-on | The external sign-in method and the service behind it | single sign-on; identity provider |
| outbox / mail server | Admin → Email | The queue of messages and the one server they go through | outbox, mail server |
| Move / controller | Admin → Move | Moving the controller's data to another machine | Move for the tab; controller for the server |
| Write a skill / Hosting | nav, page heading, docs | The place a skill is written and published; Hosting is the old internal name | Write a skill |
| publishing username / published / draft | Write a skill | The permanent first part of a public skill address, and a skill's two states there | publishing username; published and draft |
| community / public list / save to library | Community, Skills | The public catalogue and the act of copying one of its skills into your library | Community; public list; Save to your library |
| Page not found / Not found | not-found page | The heading and its eyebrow | Page not found for the heading; Not found as its group |

### Patterns

| Pattern | Where seen | Notes for later parts |
| --- | --- | --- |
| Admin section nav of thirteen flat tabs | every Admin tab | One row at 1440, folded into a labelled selector at 390. It stays put on a failed Admin read. |
| Admin collection panel grammar | Support, Email outbox, Users, Team usage, Activity | A count status, a search, counted chips and a clear-filters empty state; the same grammar as the rest of the product. |
| Admin overview card grid | Admin Overview | Four cards (version, skills.sh, database, topics) and a stage line; dates fall outside the account formatter (ADM-01). |
| A settings panel before the page's own list | Admin Users | The whole single sign-on form sits above the people list, so the page's task is below the fold (ADM-04). |
| Raw locale timestamps on Admin | Overview, Environments, Users, Email, Operator tokens | Visible dates use `toLocaleString()` rather than the account's order and time zone; `docs/ux-review.md` finding 5 did not reach Admin (ADM-01). |
| Account settings panel with Save in the panel head | Profile, Agents, Password, Sign-ins, Tokens, MCP access | One panel per section; the primary save sits in its head, and the phone keeps it in reach. |
| A failed Account read leaves the form usable | Profile | The error is one line above fallback values with Save still enabled, so a save can overwrite real preferences (ACCT-01). |
| Notifications as a feed beside preferences | Notifications | On a desk the feed is left and preferences right; on a phone they stack, feed first. A failed read makes the preference panel claim no kinds exist (NOTIF-01). |
| Activity grouped by day, with relative age and a clock | Account Activity | The log respects the account's time zone and format; the kept Project runs below it do not (ACT-01). |
| Factory list beside one detail | Factory, 1100 px and up | The list is sections (Waiting for you, Working, Finished or stopped, Other sessions) and the detail is the chosen pipeline; a phone makes the detail its own screen. |
| Factory phone action bar in two rows | Factory detail at 390 | Move to next stage, Have Gaffer look again, Tell the agent and Send back wrap to two rows and stay sticky; the floating Gaffer launcher covers the note above it (SHELL-02). |
| Three-step Factory outcome dialog | New Factory outcome | Outcome, Plan, Start; a switch between Describe it to Gaffer and Bring a plan from your agent; the project, agent and model live on the first step. |
| Gaffer as a floating panel, full screen on a phone | launcher, Gaffer chat | The launcher sits over page content and the open panel over the page's own controls (SHELL-02); on a phone the panel is modal and full width. |
| First run and failed read look alike | Write a skill | A failed read falls into the no-username state and offers Claim username (HOST-01). |
| Counted tabs on a public catalogue | Community | Lists and Skills each carry their own count and the panel count follows the active tab; search narrows both. |
| Ordinary page frame for not found | Not found | Eyebrow, heading, one sentence and a filled Back to Home; no extra shell or empty card. |
| Raw severity words and em dashes | Backups, Account, Admin | BACKUP-04 keeps raw `warning`/`error` chips; COPY-01 keeps em dashes in select options on Account and Admin. |

### Conflicts to settle in the vocabulary table, from this part

9. Factory work has an **outcome**, Gaffer follows a **goal**, and the proposal between them is a **plan**. Keep
   **outcome** for the Factory's work, **goal** for a session Gaffer follows, and **plan** for Gaffer's proposed
   pipelines.
10. A **pipeline** is a running line inside an outcome; a **pathway** is a saved, reusable line. Keep both and define
    them in the first sentence where each appears.
11. The Admin tab says **Users**, its lede says "Invite people", and its counts say "4 people". Keep **Users** for
    the tab and **people** in sentences.
12. The Admin tab says **Environments** while its panel says **Scanned machines**. Keep **Environments** for the tab,
    **machine** for the thing in copy.
13. Account calls the same place **MCP access** in the nav and **AI tool connections** in the panel. Keep **MCP
    access**.
14. **Instance administration**, **Admin** and **Instance settings** name the area, its short menu name and one tab.
    Keep **Instance administration** for the area, **Instance settings** for the tab, and **Admin** only where space
    forces it.
15. **Gaffer**, **Gaffer AI** and **Your Gaffer settings** name the feature, its settings page and its link. Keep
    **Gaffer** in copy and **Gaffer AI** only as the settings page title.
16. **Write a skill** is the page; **Hosting** is the old internal name. Keep **Write a skill**.
17. **Notification kinds**, **notification defaults** and **What you hear about** name the categories, the instance's
    defaults and the person's choices. Keep all three for their own scope.
