# Lists, Setups, Write a skill and Usage: design

23 December 2026, code at `4138bb8`. Status: approved on 23 December 2026. Nothing is built yet.
The plan is [2026-12-23-lists-setups-skills-usage.md](../plans/2026-12-23-lists-setups-skills-usage.md).

A second reader went through this against the code before it was handed over. Its findings are in the text.

## What was asked, and why

Better layout and steps for Lists, Setups, Write a skill, Usage and the pages near them; more useful and flexible options
on each; and a professional feel that makes a person at home in the product.

The reading behind this design, offered to the person who asked and not corrected: someone can open any of these pages
and get the job done without first learning how reet works inside.

What stands in the way today:

- **The header takes about 280 px** before any content, on every one of these pages.
- **Lists** opens with a box for importing somebody else's list, above the person's own. There is no sort, and the
  chosen filter is forgotten.
- **One list** shows each skill as a tall card built round a raw install command. Its skills can't be searched,
  reordered or changed several at a time.
- **Setups** puts two different things under one name. "Create a setup" only shows a command to type; the one way to
  save a setup from the browser is inside "Copy to other machines".
- **Write a skill** asks for a permanent username before a word can be written. The editor is a long form beside a
  narrow list, with two save buttons, no preview, and a "Save and publish" that stays lit when there is nothing to save.
- **Usage** opens on plan cards in a fixed order, gives agents with nothing to read as much room as the one running out,
  and folds the trend away. Cline has a second page of its own, and looks out of place when shown inside Usage.

## Goals

1. Each page leads with its main job: *find my list*, *see which machines differ*, *write*, *see what is running low*.
2. Content starts sooner at 1440 px wide: the page's own content about 200 px from the top (about 280 now), and on Lists
   the person's first list within 280 px (about 590 now).
3. More options where they are missing: sorting, remembered filters, reordering, bulk actions, preview, templates,
   renaming, a 90-day period.
4. The phone is as complete as the desktop at 390 px.
5. Everything that works today still works, including every address.

**Not goals:** a new look, new colours or a new navigation; changes to Prompts, Teams & organisations or Community
beyond the shared header; new kinds of list visibility; copying a setup in a new way; exporting usage; autosave.

**This has failed if** a page looks tidier but hides something a person used daily; if a state is shown that reet does
not know to be true; or if a draft can be lost or made public by accident.

## Constraints

- Solo user first, calm, honest about state (`PRODUCT.md`). Words follow `docs/voice-and-copy.md` and
  `docs/design/ux-review/uniformity.md`.
- Colours only from `web/src/app.css`. Nothing smaller than 14 px. 44 px targets on coarse pointers. Light and dark, 390
  px and desktop. The product's own marks (✓ ! ✕ · …), always with a word.
- No new dependency. Existing parts first: `PageHeader`, `SectionNav`, `CollectionPanel`, `ConfirmDialog`, `CopyButton`,
  `UndoToast`, `Markdown`, `dialogShell`, and the search, sort and bulk bar of `skills/SkillsPage.svelte`.
- What a role may do does not change. A control a person may not use is not shown.
- Every setting kept in the browser is per account and safe to lose.

## Approaches

| | What it is | Trade-off |
| --- | --- | --- |
| **A. Polish** | Spacing, alignment, shorter headers, clearer words. No change to steps. | Quick and safe, but the import box, the raw commands and the username gate all stay. |
| **B. Rework each page** (picked) | Keep the look and the pages; rebuild each one's layout and steps round its main job. | More work and a few server changes, one page at a time. |
| **C. One Library hub** | Merge Skills, Lists, Setups and Write a skill into one place. | Tidiest map, but it moves everything people have learnt and breaks the most at once. |

**B was picked** because the trouble is the order of things on each page, not the map between them. Also decided by the
person who asked:

- The single-list page, Cline usage and Skill insights are included. Prompts, Teams & organisations and Community get
  the shared header only.
- The publishing username is asked for only when publishing. Anyone who can write can save private skills straight away.
- A new draft stays in reet until the person switches it on for their machines. Today the first save installs it on
  every machine that follows the library. Drafts already on machines stay there.

Everything below that is not in those three points is the designer's call, open to change at approval.

## Shared header

- The sibling row (Prompts, Setups, Lists, …) comes first, then the title with its line of explanation, with the actions
  on the right. The small group label goes where the row is shown, because the row already names the group to assistive
  technology. A detail page has a link back to its parent there instead.
- On a narrow screen the row stays the single folded control it is today, reading "Skills & tools · Lists".
- At most two buttons and a ⋯ menu in a header. The primary action is last, so it sits at the right-hand edge.
- The change is made in `PageHeader`, so Prompts, Teams & organisations, Community, Skill insights and any other page
  using it get it too. `navigation.e2e.mjs` finds the label by `.eyebrow`; it is changed to check the row's name.

A **⋯ menu** is one small shared component: a button with `aria-haspopup="menu"`, arrow keys, Escape, focus back to the
button. If an existing menu can be lifted out and shared, that is better than a new one.

## Lists

```
Lists                                             [Add from an address] [Create a list]
[ search ............ ] All 5 · Mine 3 · Shared with me 2 · Teams 1  [Recently updated v] [Rows|Cards]
Team essentials        Team / organisation   12 skills   Owned by you          1 hour ago   ⋯
Launch checklist       Public community       9 skills   Alex Morgan, can view 2 days ago   ⋯
```

- **Add from an address** opens the existing import (address, preview, add) in a dialog.
- **Sort:** Recently updated (as now), Name, Most skills. Sort, filter and Rows/Cards are remembered; the search is not.
- **⋯ on a row:** Open, Copy link (only when the list has an address), Add all to my library, and for someone who
  manages the list, Settings and People, which open the list with that part showing. Deleting stays inside the list.
- "Explore community" becomes a quiet link under the lists and in the empty state. The "Legacy" filter appears only when
  there are such lists, as now.
- No match: "No lists match." with a button that clears the filter and the search.

## One list

```
Lists
Team essentials                                [Prepare a machine] [Add all to my library] [⋯]
[ search this list ... ] All 12 · Not in my library 7   [List order v]   [Add a skill]
⋮⋮ [ ] code-review   example/skills     2 of 3 use this   ✓ In your library       ⋯
       Reviews a change for bugs, risk and missing tests.
       | Run before every pull request.
-- 2 selected   [Add to my library] [Copy install commands] [Remove] [Done]
```

- A row holds the name, source, description, note, how many people use it, and whether it is in the reader's library.
  The install command moves to ⋯ as "Copy install command", or "Copy prompt" for a skill already in the library, as
  today; when copying is blocked it is shown to copy by hand. "Added by" and the install count stay in a row's second
  line where there is room.
- **Sort:** List order, Name, Most used (only when the list has more than one person), Recently added.
- **Reorder**, for someone who can edit: drag the handle, or ⋯ → Move up, Move down, Move to top. Only while the list
  is in List order with no search or filter. Moves are announced. A refused move puts the row back and says why.
- **Add a skill** opens the current form (from your library, or an address or command, with an optional note) in place
  and keeps it open for the next one.
- **Install this list**, the two commands for a list with an address, stays on the page as one folded line above the
  rows.
- **Bulk:** Add to my library, Copy install commands, Remove (with a confirmation that names the count). Checkboxes are
  always shown on desktop. On a phone "Select" turns them on.
- **⋯ in the header:** Copy install commands, Copy link, Settings, People, Delete list, each as it works today.
- The public page of a list (`/l/…`) is unchanged. It never says what is in anybody's library.

**Server**

- `PUT /api/v2/lists/{id}/order` with every skill id shown, in the new order. Needs edit access. One transaction. A
  set that differs from the list as it stands is a 409 "This list changed. Reload to see it as it is now." and changes
  nothing.
- `POST /api/v2/lists/{id}/add-to-shelf` takes an optional `ids`; left out, it adds them all as now. An id that is not
  on the list is refused.
- Whether a skill is in the reader's library is already known to the page (`inLibrary` in `ListView`), so nothing is
  added for it.
- `DELETE /api/v2/lists/{id}/skills` takes `id` more than once, in one transaction.

## Setups

```
Setups                                             [Copy to other machines] [Save a setup]
 Saved setups 2 | Recent copies 3 | From the command line 4
Work                                               [Compare again] [Copy to…] [⋯]
Read from studio 1 day ago · 2 files · offered to new machines
[✓ studio  matches]  [! laptop  differs  (Review)]  [· pi  not checked, offline]
```

- **Saved setups** is the first tab. When a person has none but has records from the command line, that tab opens
  instead. Without accounts there are no saved setups, so the page is the command-line records with no tabs.
- **Each machine is named with its state**, from the last comparison: ✓ matches, ! differs (with Review, which opens the
  existing review for that machine), · not checked, with the reason. The page says when it last compared.
- Two notices keep their place above the tabs: "A setup copy is in progress. Open it", and, on the setup offered to new
  machines, each new machine that has not had it yet, with Review.
- **⋯:** See what's inside (file names and sizes, never contents), Rename, Offer to new machines (one setup at a time,
  as now, and the menu says which one it replaces), Delete setup.
- **Save a setup** is three steps: *Machine* (online ones can be chosen, others are listed with the reason), *What to
  keep* (each file with its size, all ticked), *Name*. It ends with "Saved as Work." and a button to copy it to other
  machines. It uses the reading and saving that exist today, and today's words about what is never copied.
- **Recent copies** is the list that exists today, with its result and undo.
- **From the command line** explains in one line that `reet setup profile push` keeps these, lists them as a table,
  and opens one at full width with a link back. Everything in the present detail stays: contents, restore commands,
  revisions and what changed between them, exclusions, rename and delete. The command to make one is at the top of the
  tab.
- Existing links that open a review from an address keep working.

**Server:** `PATCH /api/v2/setup/saved/{id}` also takes `name`, with the same rules and errors as saving under a name.

## Write a skill

The header has **Import skills** (several skills or folders at once, as today) and **New skill**.

**The list** (`/hosting`) is the person's own skills in the same shape as Lists: name, description, Draft or
Published, where it stands on machines, and when it changed. Search, All / Published / Drafts, and sort by Recently
updated or Name. The machine column uses the Skills page's own line (`healthLine`), so the two pages agree; if that
read fails, the column is left empty and the list still works.

**New skill** opens a small choice: Blank, Checklist, Reviewer, Writer, or upload a `SKILL.md`. A template is a few
headings with prompts to replace, held in the web client. `?new` goes straight to a blank skill, as now.

**The editor** has the page to itself:

```
Write a skill
release-notes  Draft                                                              [⋯]
 Write | Preview | Files 1                    Name        [release-notes      ]
 # Release notes                              When should an agent use it?
 Use this when a set of changes ...           [Drafts release notes from ...  ]
                                              On my machines  ( off )
                                              Ready to publish?  ✓ Name is valid ...
-- Unsaved changes                                         [Save draft] [Publish…]
```

- **Name and "When should an agent use it?"** are fields. They write `name` and `description` in the file's header; the
  Write tab holds the instructions under it. Any other header line is kept exactly as it is and pointed out ("Also sets
  license"). **Edit as plain SKILL.md**, in ⋯, shows the whole file.
- When the header can't be read simply (no header, or a description over several lines), the editor opens the plain file
  and says why. It never rewrites a header it can't read.
- **On my machines** is a switch, off for a new skill. Off, the skill is "Saved in reet, not on your machines". On, it
  is installed on every machine that follows the library, with the Skills page's own line saying how that is going. It
  is the library's Active and Archived under a plainer name, so the Skills page shows the same thing: a draft that is
  off is in its Archived tab. On a draft with unsaved changes, turning it on saves first. On a published skill it only
  changes where the skill is installed, and never publishes unsaved text.
- **Import skills** starts them off too, with the same switch in the import step for the whole batch.
- **Preview** uses the existing safe `Markdown` view. **Files** adds, renames and removes files, by choosing or
  dropping, with the present limits.
- **Ready to publish?** checks the name, a description, and instructions with no template prompt left in them. It
  guides; the server decides.
- **Saving a draft** needs a valid name, a description and some instructions, because the server refuses one without
  them and that rule stays. When something is missing the bar says what ("Say when an agent should use it to save
  this") and the button goes to that field. The text stays, and leaving the page asks first.
- **One save bar**, always in view, clear of the Gaffer launcher and the phone's tab bar:

| State | Says | Buttons |
| --- | --- | --- |
| Draft, changed | Unsaved changes | Save draft, Publish… |
| Draft, something missing | What to add before it can be saved | Save draft (goes to the field), Publish… |
| Draft, saved | Saved 2 minutes ago | Publish… |
| Published, changed | Unsaved changes. The public page still shows the last version. | Save and update public page |
| Published, saved | Published | View public page |
| Save failed | The reason, with the text kept | The same buttons |

- **Publish…** always asks first. The dialog shows the public address, says that anyone can read and install it and
  that it can be unpublished, and has the "On my machines" switch, on for a first publish because publishing installs
  it today. When there is no username it asks for one there, empty, saying "You choose this once. It can't be changed
  later, so shared install links always lead to you." A taken or invalid name is said beside the field. If the name is
  claimed but publishing fails, the name is kept, the dialog says so, and trying again only publishes.
- The same dialog opens when a skill is published from the Skills page without a username, in place of today's message
  that sends people to Write a skill.
- **⋯:** Upload a SKILL.md, Edit as plain SKILL.md, Copy install command and Copy prompt (when published), Unpublish,
  Delete skill. Unpublish and Delete ask first.
- Kept as they are: `?item=` (editing any library skill), `?edit=`, `?import`, the name prefix, renaming, and the
  warning before leaving with unsaved changes.

**Server:** saving, importing and renaming a **draft** no longer needs a username. Publishing still does, and both the
API and the store refuse it without one. A skill's private copy and library entry do not use the username. This was
tried against the store with a throwaway change (`go test -overlay`): a draft saved with no username got its private
copy and one library entry, publishing it was refused, and after claiming a name it published with still one entry.
Renaming a draft without a username was not tried; the present code builds public addresses for it and needs a path
that doesn't.

Saving also takes an optional starting `status` for a **new** skill, `active` or `archived`. The web sends `archived`
unless the switch is on. Left out, it is `active` as now, so nothing else that saves skills changes. The status is set
in the same transaction as the skill, so no machine can fetch it in between. The switch itself uses the Skills page's
existing status route. No existing skill changes status, and there is no migration.

## Usage

```
Usage                                                 [Today | 7 days | 30 days | 90 days]
[! Claude Code: 10% of the week left ...]  [! GitHub Copilot: 5% of completions left ...]
Tokens 3.2M  up 18%  |  tokens a day  ▂▅▄▁▁▆█▆▅▅
Sessions 23          |
Cost US$4.50         |
Where it went     Agent · Model · Machine · Project     (sortable; choose a row to see its sessions)
Plan limits       one row for each plan, then one line for agents with nothing to read
Sessions          sortable
Read from the controller      Cline · Ollama Cloud · OpenCode       (Details opens in place)
```

- One page instead of three views. **Running low** appears only when a plan is low by the rule used today, least left
  first, at most three, then "and 2 more" down to Plan limits. A stale reading is never called low.
- **Trend:** tokens for each day as bars in the accent colour, each with its date and figure on hover and focus, and
  "Show as a table". Today has no chart. There is one series, so no legend.
- **Change from the period before** is shown for 7 and 30 days, and only when reet has records for the whole of that
  earlier period. It is a second read of the same route.
- **90 days** is as long as reet keeps reports, and the page says so. The server already allows the range.
- **Where it went:** tokens, share, sessions (for agents) or reports (for the rest, which is what the server counts),
  and the cost agents reported. Each row keeps today's detail: input, output, cached, reasoning and Factory stages.
  Cost can't be sorted when more than one currency is present.
- **Choosing a row** filters Sessions to those whose *latest* agent, model, machine or project it is, because that is
  all a session records. A chip says so ("Latest model: example-large ✕"), and a line under it says a session that
  changed model counts under each one above and only its last one here. When the server's 200-session limit cuts the
  list, the page says so.
- **Gaffer's model requests** keep their own section, only when there are any.
- **Plan limits** keeps every reading, its age, Check plan limits, and the reason when a plan can't be read.
- **Read from the controller** has one row for each source. Details opens the present panel in place, at the same
  width as everything else. Cline's keeps its refresh, its folders read and its full history: a choice of "This
  period" or "All recorded days". Ollama Cloud reports 30 days at most, so on 90 days its row is labelled "Last 30
  days".
- Addresses: `?view=plans` and `?view=sources` scroll to their sections. `/usage/cline` opens Usage with Cline's
  details open on all recorded days, which is what that page shows now. "Cline usage" leaves the menu. Grouping goes
  in the address as `?by=`. Who may see what does not change.

## Skill insights

It says "Skills & tools", which is the group it is in, and its content lines up with the header. Nothing else.

## Loading, failure and empty

- Every read keeps its skeleton, and on failure says what happened with **Try again**. A failed refresh keeps what was
  showing. On Usage and Setups each section fails on its own.
- Empty pages have one sentence and one button: Create a list, Save a setup (or Connect a machine when there is none),
  New skill. Usage with nothing recorded says what will appear and links to Sessions.
- A person who may only read sees the content without the actions.

## Delivery

One branch and one draft pull request, in this order, each step complete with its tests: shared header and menu;
Lists; one list; Setups; Write a skill; Usage with Cline; Skill insights and docs. Each is its own commit or few, so
the work can be read a page at a time and can stop after any step.

## How it is checked

- **Go:** list order (a permutation, a stale set, a reader refused, hidden skills kept); bulk add and remove; renaming
  a saved setup; drafts without a username saved, imported and renamed, publishing refused, and one library entry
  after claiming; a new draft that no machine is ever told about until it is switched on, and a save without a status
  still active.
- **Unit:** sorting and remembered choices; reading and writing the header, including lines it must leave alone and
  headers it must refuse; the save bar's states; ordering what is low; the period before.
- **Browser:** the suites for lists, setups, fleet setup, written skills, usage and navigation are changed with the
  pages, not removed. New: reorder by keyboard; a first skill saved with no username, switched on for machines, then
  published; and `/usage/cline`.
- **By eye:** before and after at 1440 and 390, light and dark, with no sideways scroll. Keyboard only through each
  main job.

## Left to the builder

Component and file boundaries, the template texts, exact column widths and where they fold, whether an existing menu or
drag helper is reused, and the wording of small messages within the voice guide.
