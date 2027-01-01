# Desks

A **desk** is a saved set of terminals for one piece of work: tabs, each split into up to nine panes, each pane a shell
or an agent's terminal on any of your machines. A desk saves itself to your account as you change it and opens the same
in any browser. Each shell pane keeps the folder its shell is in and, on a machine with reet updated, its own command
history, so a shell lost to a restart comes back in the same place with the same history at one press.

A desk's terminals are ordinary sessions: they count towards the session limits and they keep running when the desk is
closed. Sessions does not list one, whatever state it is in: the desk is where you see it. Opening a desk never starts a shell. A shell starts only from **New tab**, a split,
or a press on a pane (**Reopen**, **Start**, **Reopen all**, **Continue**).

For a worked example with two machines, see [A remote terminal workspace across multiple machines](remote-terminal-workspace.md).

## The Desks tab

**Desks** is a primary tab, after Factory and before Machines, for an account that can start sessions (accounts sign-in,
not a viewer): in the top bar on a desktop and a tablet, and on the phone's bottom bar (Home, Sessions, Factory, Desks,
Machines, More). It is marked as the current page on `/desks` and on an open desk. Jump lists desks too (not templates).

- `/desks` opens the desk you last opened in this browser, if it is still there; otherwise the list. The only thing a
  desk keeps in the browser is that one id (`reet.desks.last.<account>` in local storage).
- `/desks/<id>` opens a desk. `/desks/<id>#<pane>` opens it at that pane.
- **The list** shows each desk as a card: its name and colour, its tab and pane counts, the machines it spans, and pills
  for shells that need you, live shells and panes to reopen. **New desk** makes an empty desk named "Desk" (then
  "Desk 2", and so on) and opens it. **From a template ▾** lists your templates. Each card's menu has Open, Rename,
  Duplicate, Move to its own tab, Save as template, Delete and the colour swatches. The whole card opens the desk. With no desks the page says what a
  desk is and offers New desk. Your templates follow under a **Templates** heading, as cards of the same kind; a
  template's card opens the template's own page and its menu has Open, New desk from this template, Rename and
  Delete.
- **A desk** is laid out as a terminal client, and Sessions shares the frame: a side panel, one row across the top, the
  tab's panes, and a status bar.
  - **The row** holds the side panel's button, the desk's name (the switcher: your other desks, All desks, New desk and
    Move to its own tab), the tabs, the focused pane's tools, **Layout** and **⋯**, whose menu has everything else.
  - **The side panel** lists your **Machines**, sessions **Running elsewhere** (press one to add it to the tab) and
    **Saved commands** (press one to put it on the focused pane's line; it is not run). Pressing an online machine opens
    a shell there in a new tab, in the folder last used on it on this desk, and the keyboard goes to it. If that folder
    has gone, or is outside the home folder, the shell opens in the home folder and the desk says so. **Split** beside
    it opens the shell in the current tab. Its menu has In a folder…, Start an agent… and Open machine page. The panel
    can be resized, shrunk to a rail or closed, and is a drawer under 960 px.
  - **The status bar** says the focused pane's machine, its folder and the machine's readings, whether **Type in all
    panes** is on, the save state, and the key that opens the [command palette](#the-command-palette).
  - When two or more shells on the desk have stopped, a line under the row offers **Reopen all**.

**Move to its own tab** opens a desk in a browser tab of its own, leaving the window you are in as it is. Reet keeps one
desk to a window, so this is how two desks stay open side by side: each tab has its address and its own chosen tab, and
both come back as they were after a reload. From the switcher the desk already in this window is switched off, since it
already has this tab; from the list any card can be opened this way. The desk you last opened, which /desks reopens,
follows the newly opened tab.

Deleting a desk with no running shells asks "Its tabs and panes are removed. Nothing is running in it." A desk with
running shells asks whether to **End its shells** or **Leave them running in Sessions**, and says what the first means:
"Its shells are ended and leave Sessions, and their panes' command history is removed." When a shell would not end,
the page says so after the delete: "Sorted. “`<name>`” is deleted. One of its shells could not be ended. It is still in
Sessions." (or how many of them). A plain shell that had exited or was lost leaves Sessions with the desk either way.

The Desks page reads your desks, sessions and machines every 15 seconds while the page is in view, as Sessions does.
If a desk cannot be read when you open it, the page says so and offers **Try again** and **All desks**.

## Tabs

The tab bar shows flat tabs with a colour marker and an underline in the tab's colour on the current one.

- Click to switch. Double-click or F2 renames in place. With a mouse, drag a tab to reorder; a sideways drag with a
  finger or pen pans the tab bar, and Move left or Move right in the tab's menu reorders on a touch screen.
- The tab shown is each window's own: switching tab saves nothing and moves no other window. The window remembers its tab
  for the desk until it is closed; a new window opens on the tab the desk was last worked in.
- The tab's menu (right-click, Shift+F10 or ⋮) has Rename, Move left, Move right, Duplicate tab, Close tab and the
  colour swatches.
- A tab you are not looking at shows a mark when one of its shells is waiting for you.
- **+** opens a menu: **New shell…** (a plain shell on a machine, in a folder you type or browse to, under the home rule;
  it is filled in with the focused pane's machine and the folder that pane's shell is in now, else the pane's last
  folder), **Start an agent…** and **Add a running session…**.
- New tab and a split check the session limits before anything is sent, and say so with the pane card's words
  ("`<machine>` already has 24 sessions running." or "You already have 64 sessions running."). A machine that does not
  answer gives "`<machine>` is not reporting. Try again once it is back." Pressing again after a start that timed out
  asks about the same start, so it never starts a second shell.
- **Duplicate tab** copies the tab's layout, machines, folders, names, colours and start-up commands. Its panes start
  empty, because a session can be in only one pane.

Only the tab on screen has its terminals attached; a hidden tab holds no terminal and no connection, and tmux keeps its
shells running. When a tab opens, its panes attach at most three at a time, the focused pane first.

## Panes, splits and layouts

Each pane has a one-line header washed in its colour (or the tab's): its name, its machine, its folder (shortened in the
middle, in full in the tooltip), its state in a word, and a menu. The focused pane has an accent outline. Focus follows a
click, never the pointer passing over.

A shell that rang its bell says **Waiting** while you are not looking at its tab. When the tab is in view it is marked
seen and says **Running** (or **Quiet**) again, unless an approval or question still holds it open. A desk in a
background browser tab does not mark anything seen.

The pane menu has Rename, Split right, Split down, Zoom (or Show all panes), Swap with…, Move to tab…, Start-up
command…, Open in Sessions (when the pane has a session) and Close, with the colour swatches.

- **Split right** and **Split down** start a new plain shell on the focused pane's machine, in the folder its shell is
  in now, beside it. A tab holds at most nine panes. A split that would leave either half smaller than 20 columns by 8
  rows is refused: "There isn't room to split this pane."
- **Split on another machine** opens a machine and folder picker from ⋯. Pick right or below when both fit.
  If the desk has used a folder on that machine before, you can select it. The normal home-folder rule still applies.
  A failed start keeps the picker open. The original shell stays where it is.
- **Separators** sit between panes. Drag one, or focus it and use the arrow keys (2% a press), Home and End (to 10% and
  90%); a double-click puts it back at half. A drag stops at the last place where every pane still has 20 × 8 cells. The
  terminals keep their size while you drag and are resized once, when you let go.
- **Combining tabs.** Layout also brings the panes of other tabs into the current one. **Combine tabs…** opens a
  dialog listing the other tabs, all that fit ticked; untick the ones to leave out, choose **Side by side**, **Stacked**
  or **Grid**, and **Combine**. On a tab of one pane, which has nothing to arrange, the menu offers **Show all tabs
  side by side**, **stacked** and **as a grid** instead of the layouts. A tab is taken whole, in tab order, and only
  while the result stays within nine panes; one that does not fit stays as it is and the desk says so. Nothing is
  restarted, the emptied tabs go, and **Move to tab…** in a pane's menu moves a pane back out. Layout is disabled only
  when there is one pane and no other tab that fits.
- **Layout** offers **Side by side**, **Stacked**, **Grid** (as many columns as the square root of the pane count,
  rounded up), **Main and stack** (the first pane on the left at 60%, the others stacked beside it) and **Even out**
  (the same shape, every pane an equal share). A layout rearranges the panes you have; it starts and ends nothing.
- **Zoom** fills the tab with one pane (from a pane's menu, that pane, which also takes the focus). The others stay attached, hidden, so nothing they print is missed; Show all
  brings them back.
- **Swap with…** exchanges two panes' places. **Move to tab…** moves the pane, with its shell, beside the focused pane
  of a tab that has room, in one saved step, so another window never sees it on neither tab. You can also drag a pane by its header onto an edge of another pane; a preview shows the half
  it will take.
- **Theatre view** (in ⋯) folds the site's top bar, the side panel and the status bar away, leaving the row and the
  panes. It is not saved, and is not offered on a phone.
- **The command bar** runs a command in the focused shell. Focus it to see folders, recent commands and saved commands.
  The list updates as you type: `cd w` might offer `web/`, then offer the folders inside it. Use the arrows to choose
  and Tab or a tap to insert, or press Enter to take the row the arrows chose. With no row chosen, Enter or **Run**
  runs the line, and nothing runs before that. Esc first dismisses suggestions; Esc again returns to the terminal.
  Alt+Shift+K focuses the bar. Suggestions are for the bar, not the terminal prompt itself, and the machine's folder
  browser does not offer files. Agent panes use Compose instead.
  **Gaffer** beside **Run**, or **Ask Gaffer to do this** when the shell has no completion to offer, asks Gaffer about
  this shell without opening its chat panel. Gaffer's answer appears above the bar; any commands in the answer or
  proposed by its terminal tool appear as clickable rows. Choosing one pastes that command into the terminal without
  running it, so you can check it and press Enter yourself. Nothing is sent for a pane with no live shell or saved
  session.

The layout of every tab, its zoomed pane and its focused pane are saved with the desk.

## Closing a pane or a tab

A pane or tab with nothing running closes at once. Closing the last pane of a tab closes the tab. A pane whose shell has
already ended or was lost is gone for good when it closes: on a machine with `desk-shell-v1` its own command history is
removed, and a plain shell that exited or was lost is removed from Home and Sessions. A shell you had ended yourself
follows your **Terminal history default**, and an agent's session stays in Sessions, where its conversation can still be
continued. One with a running shell asks "Close “`<name>`”? Its shell is still
running on `<machine>`." (a tab asks once for all its running shells) and offers two choices:

- **End the shell** (the default; Enter chooses it): "Stops what is running in it. The session stays in Sessions as
  ended, and this pane's command history is removed." Whether the session then stays in Sessions follows your
  **Terminal history default** (Account → Profile), as Sessions' own End does: with **Remove from history after it
  ends** the line says "The session leaves Sessions, and this pane's command history is removed." instead.
- **Take off this desk**: "It keeps running, and stays in Sessions."

The arrow keys move between the two, and Cancel leaves everything as it was, as does leaving the desk while the dialog
is open. If a shell will not end, the desk says so; it is still in Sessions.

## Names and colours

A desk, a tab and a pane each have a name of 1 to 80 characters (a tab or pane may be left unnamed) and one of the
project colours: none, red, amber, green, blue or violet. Desk names are unique on an account, ignoring case. A desk, tab
or pane name with a control character, a format character (a zero-width space or a direction-changing character, for
example) or a line separator is refused by the controller; it is the rule a session title follows, so a pane's name can
always be its shell's title. A stored name written before this rule has those characters removed when it is read.

Renaming a pane that holds a session renames the session too, so Sessions and the desk agree. If the session's rename
fails, the desk says so and the pane goes back to the session's name.

A pane's colour (or else its tab's) is what Sessions shows for that session, after any colour you chose in Sessions
itself in that browser and before the project's.

## Keys

A desk's keys are Alt+Shift and one more key, read by its place on the keyboard so the layout does not change it. They
work anywhere on a desk, in a terminal too, but not in a text field (a rename, a search), and not while a dialog is
open. The letter and arrow chords are not keys a shell uses by default. The tab chords (Alt+Shift+1…9, Alt+Shift+[ and ])
are also bash's own Meta keys (`M-!`, `M-{` and so on), so the desk takes one only when there is a tab for it to go to:
with one tab, or for a number past the last tab, the key goes to the shell. Held down, only the focus arrows repeat.

| Keys | Does |
| --- | --- |
| Alt+Shift+P | Commands: the [command palette](#the-command-palette), from a text field too |
| Alt+Shift+H | This list, where each key can be changed |
| Alt+Shift+D | Split right |
| Alt+Shift+E | Split down |
| Alt+Shift+arrows | Move focus to the next pane |
| Alt+Shift+Z | Zoom the pane, or show them all |
| Alt+Shift+A | Type in all panes |
| Alt+Shift+W | Close the pane |
| Alt+Shift+T | New tab |
| Alt+Shift+[ and ] | Previous and next tab |
| Alt+Shift+1…9 | Tab by number |
| Alt+Shift+K | Command bar |

**Keyboard shortcuts** in ⋯, or in Appearance, lists them with the terminal's own (Copy, Search and Maximise) and has
**Change** beside each. Press the keys you want and they work at once. One that is already used is refused and names what
holds it; one the browser, the system or the shell needs is refused with the reason. **Reset** puts one back and **Reset
all** the lot. The arrows, the digits and Paste cannot be changed. Your keys are saved in this browser. Maximise is a
session's key: a desk pane zooms instead.

## The command palette

**Alt+Shift+P**, or the box in the top bar, opens one list of what you can do from where you are, on a desk and in
Sessions: the focused terminal's tools, the desk's actions, a shell on each machine, your sessions and desks, your saved
commands and every page. Type part of a name, use the arrows, and press Enter. An action that does not apply is there
with its reason. A saved command goes on the terminal's line and is never run. On other pages the box is still Jump.

## The tools

The row's tools act on the focused pane, so nine panes do not carry nine toolbars: Search, Compose, Saved commands and
Recent history, then Split right, Split down, Zoom and Layout. **⋯** holds the rest: Earlier output, Copy, Copy the
screen, Select text, Paste, Attach, Interrupt, Prompts, Skills, Suggested skills, Appearance, Type in all panes, Theatre
view, Keyboard shortcuts and what is done to the desk itself. A tool that does not apply to the pane is switched off,
with the reason in its tooltip. A narrow row keeps Search and Saved commands and moves the others into ⋯.

Each pane's header names the pane, its machine and its folder. The status bar shows the focused pane's machine and
current or last reported folder, with CPU,
memory and disk utilisation from the machine's resource report. CPU and memory are OS-visible utilisation; disk is
the agent's home filesystem. A stale sample is marked **Last known**, missing readings are not counted as zero, and
container-scoped readings are marked **Container view**. The visible desk checks for new values every 10 seconds; agents
typically report every 30 seconds. Fresh readings are green below 80%, amber from 80%, and red from 95%, with
text labels as well as colour. Stale readings are neutral and show their age. The bar does not check the filesystem of the current
folder or the resources of an SSH host opened inside that shell.

## Saving

Every change shows at once and is saved after a short pause (400 ms), one save at a time. The status bar says **Saving…**,
**Not saved yet** (a save failed; it is tried again, waiting 1 s at first and up to 15 s) or **Saved**. Anything not
yet saved is sent as the page goes away or is hidden, or when you switch to another desk.

- **Another window.** Every save names the version it was made on. A save that lost to a newer copy (another window or
  browser saved first) is made again on the newer copy: each waiting change is applied to it, and a change that no
  longer applies (its tab or pane is gone) is dropped. When anything was dropped the desk says "This desk was changed in
  another window. Showing the latest." Other windows of the same browser hear of a save at once and read the desk
  again. A change made in another browser shows within about 15 seconds: when the page's regular read of the desk list
  finds the open desk at a newer version, the desk is read again, and any change still waiting here is applied on top
  of it. It also shows when this page is shown again (switching back to its browser tab).
- **A refused save.** A save the controller refuses for good (any refusal but a sign-in, a timeout, a rate limit or a
  newer copy) is not tried again: the waiting changes are dropped, the desk is shown as it is saved, the status bar says
  **Last change not saved** and the desk says "reet couldn't save your last change: `<the controller's reason>`.
  Showing the desk as it is saved."
- **Too large.** A change that would take the desk over 64 KiB is refused before it is made: "This desk is as large as
  it can be. Remove a tab or shorten a start-up command."
- **Leaving with a save waiting.** A change still waiting when you switch desk or go to another part of reet keeps being tried, as
  above, until it is saved or refused.
- **A lost answer.** A save whose answer never came back may still have been stored; when the newer copy turns out to be
  that save, its changes are not applied a second time.

A desk's name and colour are saved straight away rather than through this queue; a stale one is tried once more on the
newer copy.

## What a pane says

A pane is never a blank terminal. Every state but a live shell is drawn in the pane as a card: a tag, a heading, a
sentence and its buttons, the main one first. Over a terminal that is still there (machine offline, open elsewhere) the
card is a band across the top, so the last screen stays in view. `<machine>` is the machine's name and `<folder>` the
pane's folder, `~` for home.

| Tag | Heading | Sentence | Buttons |
| --- | --- | --- | --- |
| Ended | This shell ended. | It was in `<folder>`. A new shell opens there with this pane's command history. | Reopen in `<folder>`, Close pane |
| Lost | `<machine>` restarted, so this shell was lost. | It was in `<folder>`. A new shell opens there with this pane's command history. | Reopen in `<folder>`, Close pane |
| Agent ended | `<agent>` finished in this pane. | Continue the same conversation, or start a plain shell in `<folder>`. | Continue, Start a shell here |
| Lost (an agent's pane) | `<machine>` restarted, so this shell was lost. | as Agent ended | Continue, Start a shell here |
| Folder gone | `<folder>` no longer exists on `<machine>`. | reet won't quietly open somewhere else. | Choose a folder, Reopen in home |
| Folder unavailable | reet couldn't open a shell in `<folder>` on `<machine>`. | reet won't quietly open somewhere else. | Choose a folder, Reopen in home |
| At the limit | `<machine>` already has 24 sessions running. (or: You already have 64 sessions running.) | | Try again |
| Machine removed | This machine was removed from reet. | | Choose a machine, Close pane |
| Machine offline | `<machine>` is not reporting. | The shell may still be running there. reet keeps trying; nothing you typed is resent. | Retry now |
| Open elsewhere | This terminal is open in another window. | A terminal has one keyboard at a time. | Use it here |
| Not continued | reet couldn't read your projects just now, so this conversation was not continued. | | Try again, Start a shell here |
| Not started | `<machine>` · `<folder>` | | Start |

Where the agent's own resume is not on offer, an agent's pane says only "Start a plain shell in `<folder>`." and offers
Start a shell here. A pane on a machine without `desk-shell-v1` shows its terminal with one line under the header:
"Update reet on that machine to keep this pane's folder and history." A template's panes keep only the buttons that do
not start a shell. The table is `PANE_CARDS` in `web/src/lib/desks/paneState.ts`; the component and its unit test both
read it.

**Choose a folder** opens the folder browser on the pane's machine and reopens there; **Choose a machine** lets you pick
a machine and a folder. A folder chosen this way keeps the home rule (below). **Start** opens a pane that has never had a
shell in its folder, or in home when it has none.

## Reopen and Reopen all

**Reopen** starts a fresh plain shell for a pane whose shell ended or was lost, in the pane's last folder, and puts it in
the pane. On a machine with `desk-shell-v1` the new shell loads that pane's own command history. An agent's pane reopens
as a plain shell. Nothing that was running in the old shell is restarted: a restart ends processes, and reet brings back
the place and the history.

The old shell's session is removed from history as the new one takes its pane, so Home and Sessions never list it as a lost
session. So is a shell that could not start. A shell you had ended yourself and an agent's session are kept, as when a pane
closes.

Before anything is sent the browser checks the session limits; at a limit the pane says so and offers Try again. If
another window reopened the pane first, nothing is started and the pane shows that shell.

**Reopen all (N)** appears under the desk's row when two or more panes, on any tab, are ended or lost shells on a machine
that is still enrolled. It reopens them one at a time and then says "Reopened N." or which could not be reopened and
why. A pane that a try has already found a reason not to reopen (folder gone, at the limit) is left out until you try it
again yourself.

## The live folder

A machine with `desk-shell-v1` reads the folder each running session's shell is in (tmux's `pane_current_path`) on its
regular sweep, about once a second, and once more just before it ends a shell, and reports it when it changes. The
controller keeps it on the session record and on the desk pane that holds the session, so the pane's folder outlives the
shell. The pane's header shows it. This works for any shell and for an agent's terminal; it needs nothing in your shell
set-up.

A folder change never makes your own unsaved desk edits stale: it does not move the desk's version on.

## Reopening outside your home folder

Shells that reet starts in a folder keep the **home rule**: the folder must be inside the machine user's home. A desk
pane is the one exception. It may reopen in a folder outside home, any folder the machine's user can enter, but only
when that folder is the one **the machine itself last reported for that pane's live shell**.

The controller keeps those reports apart from the desk, in `desk_pane_dirs`, because anyone who can write the desk could
write any folder into it. Only a report made while that pane's own shell was live (creating, running or ending), by the
machine the pane names, is kept there; a session that had already ended when it was put on the pane moves no trust. On a reopen the controller sends that folder as the desk pane's own folder only when it
matches the report; every other folder (one you chose, one in a copied desk, one written by an older browser) is sent
under the home rule. The machine then checks the folder exists, is a folder and can be entered; if not, the pane says
**Folder gone**. A folder refused under the home rule says **Folder unavailable**. A folder is never swapped for another
one quietly.

Forgetting a machine (removing it from the machines list) keeps its enrolment, so its shells, their desk panes and what
it reported for them stay. Revoking a machine's enrolment removes its sessions, so in the same step every desk pane
holding one is emptied and what that machine reported for desk panes is removed.

## Per-pane command history

On a machine with `desk-shell-v1`, a plain shell started for a desk pane (New tab, a split, Reopen, Start) keeps its own
history, beside your usual one.

- **Where.** On the machine only, under the machine user's home: `~/.reet/desks/history/<pane>.bash` or
  `<pane>.zsh` (files 0600, folders 0700). The small start-up wrapper reet writes is under `~/.reet/desks/shell/`,
  rewritten each time such a shell starts. Neither the controller nor the browser keeps history.
- **bash.** The shell is started with reet's rc file, which loads your files as a login shell would (`/etc/profile`,
  then the first of `~/.bash_profile`, `~/.bash_login` and `~/.profile`), each guarded so one that fails does not stop
  the shell, then points `HISTFILE` at the pane's file, turns on `histappend` and puts a small function in front of your
  `PROMPT_COMMAND` that runs `history -a` and hands the last command's exit status on, so your own prompt command still
  sees it. Each command is on disk as soon as it has run, so a crash or a restart keeps it.
- **zsh.** The shell is started as a login shell with reet's `ZDOTDIR`, whose `.zshenv`, `.zprofile`, `.zshrc` and
  `.zlogin` load yours from your own `ZDOTDIR` (or home). While each of your files runs, `ZDOTDIR` is yours (unset when
  you have none), so a `~/.zshenv` that sets a default such as `export ZDOTDIR="${ZDOTDIR:-$HOME/.config/zsh}"` is
  followed for the files after it. They then point `HISTFILE` at the pane's file, set `SAVEHIST`
  when yours is not set (to your `HISTSIZE` or 1000, whichever is larger) and turn on `INC_APPEND_HISTORY`. `ZDOTDIR` is
  handed back to yours once start-up is done.
- **Other shells** start exactly as a plain shell does today, with no wrapper. They get the live folder and Reopen, but
  no history of their own.
- **History drawer.** For a desk pane's shell, History shows two groups: **This pane** first, then **This machine**
  (your usual `.bash_history` and `.zsh_history`). The pane's entries take at most half of the drawer's 500 entries and
  of its size, so the machine's history is never crowded out. See [Shell command recall](terminal-command-history.md).
- **What removes it.** **End the shell** (closing a pane with a running shell) removes the pane's history file (and the
  lock and new copy zsh keeps beside it), and again three seconds later in case the shell saved one last command on its
  way out, unless a new shell for that pane has started by then. Closing a pane whose shell had already ended or was
  lost removes it too, and so does deleting a desk with **End its shells**, for its running shells and for those that
  had already ended. **Take off this desk** keeps the file with the shell, which keeps running in Sessions.
- **The sweep.** When reet starts on the machine it removes history files under `~/.reet/desks/history/` that have not
  changed for 90 days and that no session in its registry was started for. It removes only regular files named as a
  pane's history, never follows or removes a symlink, and never stops reet starting.

The history is your shell's own: its size is your `HISTSIZE` and `HISTFILESIZE` (or `SAVEHIST`), and what it saves is
up to your shell.

## Logging a pane's output to a file

A pane with a live terminal has a switch in its menu, **Log output to a file**. It is off until you switch it on, for
that pane only, and nothing is written while it is off.

- **Switching it on.** The first time in a browser, a dialog says what happens: "Everything printed in this pane,
  secrets included, is written to a file in ~/.reet/desks/logs on `<machine>`, until you switch it off, the shell ends or
  the file reaches 64 MiB." **Start logging** starts it; Cancel changes nothing and the dialog is shown again next
  time. After that the switch starts a log without asking.
- **While it is on** the pane header says **Logging** beside the status, on a phone too, and the menu says which file:
  "Writing to ~/.reet/desks/logs/`<file>` on `<machine>`." The switch has a tick; pressing it again stops the log.
- **Where the file is.** On the pane's machine, in the home folder of the user reet runs as:
  `~/.reet/desks/logs/<session id>-<UTC time>.log`. The machine chooses the name; nothing the controller sends is part
  of it. The folder is mode 0700 and the file 0600, the file is made new each time (never an existing one, never
  through a symlink) and the folder is refused if it is a link or another user's. The file holds what the terminal
  printed from the moment the log was switched on, escape sequences and all: `less -R` or `cat` shows it as it looked.
- **When it stops.** When you switch it off, when the pane's shell ends, or when the file reaches 64 MiB. At the cap
  the header says **Log full** and the pane says "Logging stopped: the file reached 64 MiB. Switch it on again to
  start a new file." Switching it on again starts a new file; the full one is left as it is.
- **How long a file is kept.** Each time a log is switched on, on any pane of that machine, reet removes the finished
  log files in that folder that have not changed for 30 days. A file belonging to a terminal that is still running is
  never removed, however quiet it has been. Nothing is removed at any other moment, so on a machine where no log is
  ever switched on again the old files stay; copy a log you want to keep somewhere else.
- **A reet restart on the machine** does not stop a log: the copy is done by a small reet process the machine's tmux
  server started, and the page reads whether a log runs from tmux and which file it is from the folder. A reet update
  does not stop it either: the running copy carries on, and the next log uses the new reet. A machine reboot ends the
  shell and its log.
- **A locked machine** (`reet agent lock`) starts no log and does not say where one is. A log that is running can still
  be switched off from the desk.
- **An older machine.** The switch is shown switched off with "reet on `<machine>` is too old to log output. Update it
  there." It needs the `pane-log-v1` feature, and terminal access on.
- **Activity** records each time a log is switched on or off, with the session, the machine and the file's path.

What it does not do: the log never leaves the machine (the controller is told only whether it runs, the path and the
size, and has no way to read it); reet never rotates or compresses a log file, and removes one only as described
above; what you type is in the log only as far as the terminal printed it back; and a Gaffer chat has no log.
The route is `POST /api/v2/terminal/sessions/{id}/log` with `{"action": "on" | "off" | "status"}`, under the terminal
routes' rules.

## The start-up command

A pane can hold a start-up command of up to 2,000 characters (**Start-up command…** in the pane menu). reet never runs
it on its own. After this window reopens or starts the pane's shell, a band above the terminal shows the whole command
with **Run** and **Dismiss**. Run waits until the terminal is connected, then types the command and Enter once. Opening a
desk, or a shell started any other way, offers nothing.

A command with a hidden character (a line break, a control character, a format character such as a zero-width space, or
a direction-changing one) is refused when you save it, and if one is already stored the band says "This command has
hidden characters, so reet won't run it. Edit it first." and Run stays off. The controller also refuses control, format
and line-separator characters in a start-up command or a tab or pane name.

## Type in all panes

**Type in all panes** (in ⋯, or Alt+Shift+A) sends what you type in the focused pane to every other pane of the tab that is
live, on screen and connected. It needs two or more such panes; a pane hidden by zoom or reading Earlier output does not
receive.

- **What it sends:** keys you type (and the on-screen keys), your own pastes (keyboard, Paste, the menu) and text sent
  from Compose. Only input made in the focused pane goes to the others.
- **What it never sends:** Run (the start-up command), Commands, Prompts, Skills, Attach, Interrupt and the History
  drawer's Run and Paste to edit stay with the focused pane. Answers the terminal makes to its program are never copied.
- **The first time** in a page's life it asks: "Type in all panes? Everything you type, paste or send from Compose goes
  to all N live panes on this tab until you turn it off or change tab." with Cancel and **Type in all N**. After that the
  button turns it on at once. Nothing about it is saved; it is off whenever a desk opens.
- **While on**, a stripe says "Typing in N panes on this tab. Turns off when you change tab." and every pane the input goes
  to, the one you are typing in included, says **Receiving** in its header (N counts them all).

Before each input goes on, every receiving pane is checked as it is at that moment; if anything is wrong, nothing is
sent to any other pane and the mode turns itself off with a reason:

- you change tab or desk, or the screen becomes a phone (it turns off quietly);
- the panes on the tab change: a pane is split, closed, moved, swapped, zoomed or laid out, here or in another window,
  or a receiving pane opens Earlier output ("Stopped typing in all panes: the panes on this tab changed.");
- a receiving pane drops its connection, its shell ends or it is opened in another window ("… `<pane>` is no longer
  connected.");
- a paste another pane would hold for review, for example several lines into a program that does not take a paste as
  one block ("… `<pane>` would run this paste line by line."), or one it would hold for another reason ("… `<pane>`
  would need to review this paste.");
- a send fails partway ("… only `<panes>` received the last input.", naming the ones that did).

Dragging a separator does not turn it off. It is not offered on a phone or on a template.

## Duplicate and templates

- **Duplicate** (desk menu or card menu) makes "`<name>` copy" with every tab, layout, machine, folder, name, colour and
  start-up command, and no sessions: every pane starts empty, with new pane ids, so it has no history of its own yet.
- **Save as template** makes "`<name>` template" the same way, marked as a template. A template holds no sessions and
  starts nothing. It appears under **From a template ▾**, which makes a new desk from it (named after the template
  without " template"), and as a card in a **Templates** group below your desks, whose menu has Open, New desk from this
  template, Rename and Delete.
- A template opened by its address says "This is a template. Make a desk from it to start shells." with **New desk from
  this template**; its panes offer no Start, Reopen or split.

Templates count towards the 50 desks.

## Adding what is already running

- **Add to a desk…** is in a running session's actions menu on Sessions and on Home (not for a chat). Choose a desk and
  a tab of it, or **A new tab**; the session goes in a new pane beside that tab's focused pane.
- **Add a running session…** in a desk's **+** menu does the same from the desk's side, into a new tab, listing the
  running sessions that are not already on this desk. A session that is already on another desk is offered as **Move
  here**: "It is on “`<desk>`” now. Moving it closes its pane on that desk; a tab’s only pane stays, empty." The old
  pane's neighbours take its space. If the move takes it off the old desk but cannot add it to the new one, the dialog
  says it is on neither desk and still running in Sessions.
- **A pane shows a terminal, never a chat.** The controller refuses to save a desk that newly holds a session open as a
  chat (409, `desk_session_chat`): "“`<title>`” is open as a chat, and a desk pane shows a terminal. Switch it to its
  terminal first, from its header in Sessions, then add it." A session already on a desk that is switched back to its
  chat stays there, and its pane says **“`<agent>` is a chat now.”** with **Open the chat** (to Sessions) and **Close
  pane**; it attaches nothing, and the pane is a terminal again once the session is switched back.
- **Home and Sessions leave desk sessions out, in every state.** A session on a desk is not in Home's list of work,
  its board, its count of open sessions, **Waiting for you**, the bell or the tab title, and not in the Sessions
  page or its session panel; the desk is where you see it and recover it, even when it needs you (an approval, a
  question, a failure, work to review). A template's sessions do not count, and a Factory pipeline's session shows as
  its pipeline. The session listing marks a desk session, so a desk list that cannot be read does not let one back on
  to Home or Sessions; the desk is still where it is seen.

A session can be in only one pane across all your desks.

## Start an agent from a desk

**Start an agent…** in the **+** menu opens the usual [Start an agent](start-agent-session.md) form on the focused
pane's machine, with its folder project when the pane's folder is one. It begins on the agent's own terminal, as a pane
shows a terminal; you can still choose a chat. After **Start** the steps stand in the form's
place, with the same buttons as [on the session's page](start-agent-session.md#after-you-press-start): **Stop**, **Try
again**, **Change the setup** and the rest. Once the agent has started it opens in a new tab as an agent's pane.

**Back** and Escape return you to the desk and stop nothing. A line there says how the start stands, "“Fix the login
page” is still starting. It will be in Sessions.", with **Open it**, and **Dismiss**, which only takes the line away. An
agent that starts after you left the steps gets no tab: it is in Sessions. If you leave the desk, the next desk you open
says how the start stood, and a [notification](notifications.md) tells you if it fails or needs an answer.

A Gaffer chat cannot be a pane, and a desk may have no room for another tab: such a session is left in Sessions and the
desk says so. The steps on a desk have no message box: to write to a chat while it starts, go **Back** and press **Open
it**. If you had typed something for a chat before you pressed **Change the setup**, the desk shows that text, and what
becomes of it, until the chat has it or you dismiss it.

An agent's pane has no history of its own. When the agent ends, **Continue** (where the agent's resume is on offer)
starts the continued session in the same pane, with the session's project; if your projects cannot be read just then, a
session in a project is not continued and the pane says **Not continued**.

## On a phone

A phone shows one pane at a time, edge to edge, with the tab bar (it scrolls) and the pane names as chips under it to
switch panes. Each chip names its machine and distinguishes an offline machine from a lost shell.
The side panel is a drawer there, and starts with the site's pages and **All desks**; the machine's readings are in it
too. A pane has no header of its own. If a layout change has not been saved, the warning stays visible on a phone.
Splits, separators, Layout, zoom, swap, move and Type in all panes are not offered, and the saved layout is
left as it is for a larger screen. Alt+Shift+arrows step through the panes in order. Every target is at least 44 px.

## Limits

| Limit | Value | Where it is applied |
| --- | --- | --- |
| Desks an account (templates included) | 50 | controller |
| Tabs a desk | 20 | controller and browser |
| Panes a tab | 9 | controller and browser |
| A desk, tab or pane name | 80 characters | controller and browser |
| A start-up command | 2,000 characters | controller and browser |
| A desk's document | 64 KiB | controller |
| A split | 10% to 90% | controller and browser |
| A pane's size | 20 columns by 8 rows | browser |
| Live sessions a machine | 24 | browser only |
| Live sessions an account | 64 | browser only |
| Live sessions a machine, terminals and chats together | 32 | machine |
| A pane's output log | 64 MiB a file | machine |
| A finished output log is kept | 30 days after it last changed | machine |

The session limits count creating, running and ending sessions, desk panes or not. The first two are checked by the
browser (here and in Sessions); the controller does not count them. The machine's own limit of 32 is what stops a start
the browser's check did not see (another browser, a Factory run): it refuses the 33rd terminal or chat, and the pane
or dialog says the machine is at its limit.

## Machines without the update

The machine side of desks is the `desk-shell-v1` feature, negotiated on the machine's connection. A controller never
sends a desk field to a machine that did not negotiate it, and such a machine never sends one.

A machine without it can still be on a desk: its panes show their terminals, New tab and splits start plain shells in a
folder where the machine has `shell-dir-v1`, and Reopen opens a shell in the pane's folder under the home rule. What it
does not do: report the live folder (the pane keeps the folder it was opened in), keep per-pane history (History has no
This pane group), open a folder outside home, or remove a pane's history. A live shell pane on it says "Update reet on
that machine to keep this pane's folder and history." A machine too old even for `shell-dir-v1` answers a reopen in a
folder with the same words.

## Where the code is

For anyone changing desks: the page is `web/src/lib/desks/`; the record and its rules are `internal/desk` and
`internal/store/store_desks.go`; the routes are `internal/api/desks.go`; what a machine does for a desk pane is
`internal/terminalhost/desk_shell.go` and `live_dir.go`, under the `desk-shell-v1` feature.

## Routes

Every route needs an account browser session (not a token or a viewer) and, for a write, the same origin; these are the
terminal routes' rules. Every write names the version it read as `expect` and a stale one is answered 409 with the
current desk. All but Reopen still work while remote terminals are turned off on the controller.

| Route | Does |
| --- | --- |
| `GET /api/v2/desks` | Summaries: id, name, colour, template, position, version, tab and pane counts, the session ids and machines each holds. A desk saved by a newer reet is left out. |
| `POST /api/v2/desks` | Makes a desk: `name`, `colour`, `template`, and `from` (a desk to copy without its sessions). |
| `GET /api/v2/desks/{id}` | One desk with its document. |
| `PATCH /api/v2/desks/{id}` | `expect`, and any of `name`, `colour` and the whole `doc`. |
| `DELETE /api/v2/desks/{id}` | `expect` and `endSessions`. With `endSessions`, its running shells are ended and removed from Sessions, each pane's history with them; a shell that had already ended, on a `desk-shell-v1` machine, is sent an end that only removes its pane's history. Answers `left`: the running shells that would not end. |
| `POST /api/v2/desks/reorder` | `ids`: every desk once, in the new order. The list has no control for this yet. |
| `POST /api/v2/desks/{id}/panes/{pane}/reopen` | `expect`, and `home` to reopen in home. Answers the desk and the new session. |

The terminal routes take two desk fields: a create (`POST /api/v2/terminal/sessions`) takes `deskPane`, the pane a plain
shell is for, and an end takes `forgetDesk`, which also removes that pane's history on a `desk-shell-v1` machine, for a
shell that has already ended or was lost as well. The end's own `removeHistory` says, as always, whether the session
leaves Sessions; `forgetDesk` never sets it. An older machine is sent a plain end, which for an ended shell does
nothing.

| Code | Status | Means |
| --- | --- | --- |
| `desk_invalid` | 400 | The request or document breaks a rule (the message says which), a template was asked to reopen, or `deskPane` is not a valid id. |
| `desk_missing` | 404 | That desk isn't on this account. |
| `pane_missing` | 404 | That pane isn't on this desk. |
| `desk_stale` | 409 | Someone changed this desk; the body carries `desk`, as it is now. |
| `desk_full` | 409 | The account has 50 desks. |
| `desk_name_taken` | 409 | Another desk already has that name. |
| `desk_session_taken` | 409 | A session can be in only one pane. |
| `pane_live` | 409 | This pane's shell is still running. |
| `machine_gone` | 409 | This machine was removed from reet. |
| `machine_offline` | 409 | The machine is not reporting. |
| `folder_gone` | 409 | The machine says the folder no longer exists or cannot be entered. |
| `folder_unavailable` | 409 | The machine couldn't open a shell in that folder (for example outside home without its own report). |
| `shell_dir_unsupported` | 409 | Update reet on that machine to keep this pane's folder and history. |

Other refusals from a reopen are the terminal create's. The audit records `desk-created`, `desk-deleted` and
`desk-pane-reopened` (with the folder and whether it was outside home).

The tables are `desks` (one row a desk, its document as JSON), `desk_sessions` (which desk and pane hold each of an
account's sessions, keyed by account and session, so a session is in one pane only) and `desk_pane_dirs` (the folder a
machine last reported for a pane). A desk with a schema newer than this reet's is neither listed nor overwritten, and one
whose stored document cannot be read is left out of the list and logged rather than failing it.

A session removed from Sessions' history (archived there, or ended with its removal asked for) is taken off the desk pane
that held it in the same step, and the desk's version moves on, so a pane never names a session Sessions no longer
shows; the pane then reads **Not started** and offers Start. A reopen that finds the desk changed in another window
starts nothing, and the session it had reserved is removed from history at once.

## Not done and not verified

- **A pane's output log has not been run on a real machine**, on macOS, or on tmux 3.2 by hand; its tests ran on Linux
  with tmux 3.4. The copy is done by reet itself (tmux starts `reet pane-log-copy`, which is not in the help), which
  opens the file without following a link, refuses anything but a plain file of its own user with mode 0600, and
  counts the bytes to stop at 64 MiB; no shell limit is involved any more.
- **The shell tmux uses still starts the copy.** tmux can only be given a shell command, so the machine's tmux runs
  one line that starts reet by its own path. If that path no longer holds reet when a log is switched on, the log is
  refused; nothing else copies in its place. Someone already running as the same user on the machine can still do
  what that user can: read the logs, or replace reet itself.
- **Old log files are removed only when a log is switched on**, not on a timer, and the 30 days is not a setting. A
  log left running by a tmux server reet no longer manages is protected only by having changed in the last 30 days.
- **The page learns that a log stopped at its cap within half a minute**, not at once, and only for a pane that is
  open on a desk.
- **On a locked machine the desk cannot read whether a log runs.** A page opened after the lock shows the switch
  switched off with the lock's sentence, even if a log is running; unlock the machine, or end the shell, to stop it.
- **A pane piped by something other than reet** (a `tmux pipe-pane` you ran yourself) refuses the switch.

- **zsh per-pane history is verified on Linux only.** The wrapper's real-shell tests (both wrapper tests, and a
  `~/.zshenv` that defaults `ZDOTDIR` to `~/.config/zsh`) ran on Linux with zsh 5.9. They have not been run on macOS,
  whose `/etc/zshrc` sets `HISTFILE` itself; the wrapper sets the pane's file after it, but that is unchecked there.
- **A `ZDOTDIR` set before the shell starts is not followed.** One exported in the environment the shell starts in, or
  defaulted system-wide in `/etc/zshenv`, is not honoured by reet's wrapper; only one set in your own `~/.zshenv` is.
- **A real machine reboot has not been tested.** Restore after the tmux server ends is tested, on a private tmux
  socket of the test's own with a real bash: the server is ended with the pane's shell in it and started again, the
  shell is reported lost, and a reopen through the route opens a new shell in the pane's last folder with the pane's
  command in its history. A shell killed outright, and one ended and reopened outside home, are tested too. A whole
  machine restarting, with reet's service starting again, is not.
- **After a reboot, a folder on a mount that is not there yet** (a network share, an encrypted volume not yet unlocked)
  reads as **Folder gone**. Reopen again once it is mounted.
- **The last folder can be one sweep stale.** The machine reads it about once a second and once more before it ends a
  shell; a shell lost to a crash or a reboot keeps the folder from the last read, so a `cd` in the second before is
  missed.
- **Downgrading reet on a machine** that has started desk pane shells can stop its terminals: an older reet reads the
  machine's session registry strictly and refuses the desk field a `desk-shell-v1` create left in it, so it cannot open
  the registry. Update reet on that machine again to bring them back.
- **bash 3.2 (macOS).** A brand-new pane's shell shows a placeholder line, `: reet desk history`, on up-arrow or in
  `history` until its first command is saved. Run by mistake it does nothing.
- **bash is interactive, not a login shell.** It loads your login files, but `logout` refuses and `~/.bash_logout` is
  not read. zsh is a login shell.
- **Some history files wait for the sweep.** A controller restart while a pane is being ended forgets that the end
  should remove the pane's history, and a reet restart on the machine within three seconds of the end skips the second
  removal; ending a shell from Sessions after it was taken off a desk never asks. Those files stay until the 90-day sweep
  removes them, and only once the machine's registry no longer holds the session started for that pane.
- **A newline in a folder name** is printed by current tmux as `_`, so the folder is recorded under the wrong name. A
  reopen then opens only if a folder of that name exists, and otherwise says Folder gone; it never opens elsewhere.
- **Shells other than bash and zsh** get the live folder and Reopen only; fish history is not kept per pane.
- **A pane's history follows the pane its shell was started for.** A session added from Sessions has none of its own
  until the pane is reopened; a session moved to another desk keeps writing to its first pane's file.
- **Gaffer chats cannot be panes.**
- **No sharing and no export.** A desk belongs to one account.
- **No splits on a phone.**
- **The desk list cannot be reordered.** Desk order can be set through `POST /api/v2/desks/reorder` only; the list has
  no way to move a card.
- **Reopen all** gives up waiting for a reopened pane after about half a minute and counts it as reopened; the 15-second
  read shows it when it arrives.
- **The session limits** are the browser's; another browser or an older page can start more.
- **Some joined emoji are refused in names.** A desk, tab or pane name (or a start-up command) holding a zero-width
  joiner, as some emoji sequences do (a family, a flag with a modifier), is refused with a message about a control
  character, and such characters are removed from a stored desk when it is read.
- **Removing a session that is still ending** from Sessions empties its pane at once, while its shell may still be
  stopping; the pane then offers **Start**.
- **The tab bar for screen readers.** The tab list holds only the tabs: it claims them with `aria-owns`, and each tab's
  ⋮ button and the rename field sit beside it. This was checked in Chromium's accessibility tree only, not with a screen
  reader.
- **The floating Gaffer button is not shown on an open desk**, so nothing covers a terminal. Ask Gaffer from the
  command bar instead; its answer appears there and pastes commands into the terminal without running them. The
  floating button is on every other page.
- **Ending an agent from a desk** (End the shell on an agent's pane) does not repeat the warnings Sessions' own End
  dialog gives about a Factory outcome or a worktree.

When a monitored filesystem on the focused machine is low, **Check disk space** opens its Machines page.
The filesystem detail there distinguishes home, Reet data and known project locations, and shows free inodes when
available. The Desk utilisation meter still measures home. Reet watches space; it does not clean files up.
