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
