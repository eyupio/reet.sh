# Desks and Sessions as a terminal client: design

23 December 2026. Status: approved by the owner on 23 December 2026.

Mock-ups: [docs/design/terminal-client](../../design/terminal-client/index.html), with
`?screen=desk|session|start|palette|themes|phone` and `&theme=dark|light`.

## Intent and why

The owner asked for the Desks and Sessions pages to look and work better, with more functions and more to set to
taste, so that a person feels at home and it reads as a professional terminal client.

Measured at 1440×900 on today's build, a desk spends 281 px on six stacked bars before the first line of terminal
text, and a session's terminal spends 316 px. On a 390×844 phone a desk spends 374 px. Sessions says a session's name
three times and its state three times. Machines, which is where work on a remote shell begins, are on neither page.
The default dark terminal is brown inside green pages.

## What the owner decided

| Decision | Choice |
| --- | --- |
| Layout | One frame for both pages: a side panel of machines, one slim row for tabs and actions, a status bar at the foot. reet's top bar stays. |
| Command palette | Yes: one keyboard entry point for actions. |
| Themes and text | Yes: more themes with a live preview, line spacing, and a different theme for each machine. |
| Scrollback | Every new shell keeps 10,000 lines in place of 5,000, with no setting. The owner first picked a setting from 1,000 to 25,000. The lines are kept by tmux on the machine and not in the browser, so a browser setting would have done nothing. |
| Own shortcuts | Yes: change the desk and terminal keys, with a warning for a clash or a key the browser keeps, and a reset. |
| Terminal comforts | Yes: open web links after a confirmation, session tabs that survive a reload. The owner also picked a match count in search, which reet already has; an optional pattern search takes its place. |

## Goals

1. On a desk at 1440×900, terminal text starts no lower than 140 px. In a session's terminal, no lower than 150 px. On
   a 390 px phone, a desk's no lower than 160 px.
2. A shell on any machine that is online is one click away from either page.
3. Everything a person can do today can still be done, by a button, a menu or the palette, and nothing is reachable by
   keyboard only.
4. The two pages use the same parts for the side panel, the tools and the status bar, so what is learnt on one holds
   on the other.
5. Every choice in Appearance is seen on the open terminals as it is made.

## Non-goals

- Moving files, forwarding ports, marks beside each shell command, a log viewer, and searching the output of several
  sessions at once. They are separate pieces of work, some with server and protocol changes.
- Any change to the server or the terminal protocol. This is all in `web/`, but for the 10,000 lines, which is one
  tmux option on the machine.
- The older list at `/sessions?view=list`. It is left as it is.
- Importing themes, custom colours or choosing a font family.
- Keeping these preferences in the account. They stay in the browser, as terminal appearance does today.
- A new look for a chat session beyond its one-line header, side panel and status bar.

## Anti-goals

- **Saving height by hiding what matters.** A pane that is not running, a lost connection, a session that needs the
  person and Type in all panes being on must each be seen without opening anything.
- **A row of icons nobody can read.** Each has a name on hover and to a screen reader, and the ⋯ menu uses words.
- **Taking keys from the shell.** No default is a chord a shell or a full-screen program commonly uses.
- **Running something by surprise.** A saved command is put on the line, not run. A link is never opened without
  asking.

## Approaches

The owner chose A from sketches of all three.

- **A. Terminal client (chosen).** One frame for both pages: machines at the side, one row, a status bar. It costs the
  most work, and the side panel takes 248 px of width, which is why it can be closed. It is the only one that puts
  machines where the work starts.
- **B. Tidy the bars.** Keep both pages as they are and merge rows. It is the least work and wins most of the height,
  but the pages stay different and machines stay elsewhere.
- **C. Terminal only.** Hide everything until it is asked for. It gives the most room, but a new person sees no way
  in, and Theatre already does this for those who want it.

## The design

### The frame, on a desktop

- **Top bar:** as today, 48 px high on a desk and in Sessions rather than 60. The bell and the account stay.
- **Side panel:** 248 px at first, closed and opened by the first button in the row. It is today's Sessions panel,
  used by both pages: dragging it wider or narrower, the narrow rail, Keep open, and the widths at which it docks or
  becomes a drawer all stay (`panelLayout.ts`). One saved layout serves both.
- **Row:** 44 px.
- **Status bar:** 30 px.

### The side panel

**Machines** comes first on both pages. Each row has a dot (online, offline), the name, and the CPU figure or
`offline`. A click opens a shell there: a new tab on a desk, a new session in Sessions. It opens in the folder last
used on that machine from this desk, or the home folder. A second button on a desk's rows splits the focused pane with
a shell on that machine. The row's menu has In a folder…, Start an agent… and Open machine page. An offline machine's
row says so when pressed and starts nothing. The shell runs on the machine itself; a microVM is chosen in the full New
session dialog, as today.

Live plain shells that are not on a desk are listed under their machine, one line each. This is how a shell opened
from here is found again once its tab is closed. The session list goes on leaving them out, as it does now on purpose.

On a **desk** it is followed by:

- **Running elsewhere:** live sessions that are not on this desk, without chats, which a pane cannot show. A click
  adds one as a tab. One that is on another desk names that desk, and a click asks before moving it, as Add a running
  session does. Those that need the person come first and say so.
- **Saved commands:** a click puts the command on the focused pane's line and does not run it, as the drawer does
  today.

In **Sessions** it is followed by Projects and the session list, as now, with its grouping, order, filters and search.
Its rows become two lines, title then machine and state, so that a title is no longer cut to six letters. A row's menu
appears on hover and focus, and always on a touch screen.

### A desk

- **Row, left to right:** panel button, desk name (the switcher), tabs, +. Then the tools for the focused pane:
  Search, Compose, Saved commands, Recent history. Then Split right, Split down, Zoom, Layout and ⋯.
- **⋯ holds the rest in words,** in three groups. This pane: Earlier output, Copy, Copy the screen, Select text,
  Paste, Attach, Interrupt, Prompts, Skills, Suggested skills. View: Split on another machine…, Type in all panes,
  Theatre, Appearance, Keyboard shortcuts. This desk: everything in today's desk menu.
- **When tabs need the room,** the tools give way first: Compose and Recent history move into ⋯, and then the tabs
  scroll. The name keeps at least 120 px.
- **Pane header:** 32 px. A colour bar, the name, the machine and the folder. The tint of the pane's colour stays but
  is fainter. A state word is shown only when it is not Running.
- **Status bar:** the focused pane's machine, folder, CPU, memory and disk. On the right, Type in all panes (a button,
  and filled with the accent colour when on), the save state, and Commands with its key. This replaces the band under
  the toolbar.
- **Type in all panes** keeps its confirmation, its stripe over the panes and its rules.
- **Notices, start-up and state cards, dialogs:** unchanged.

### A session

- **Tab row:** panel button, open sessions, +, New session.
- **Session row,** 44 px in place of 96: state dot, title, one line of facts, the same terminal tools, Chat /
  Terminal, Details, ⋯. What the taller header held goes in Details or ⋯.
- **The terminal's own header and footer are not drawn while it is live.** When it is not, the header is back with the
  state and its button (Retry, Reconnect or Continue here).
- **Status bar:** machine, folder, readings, approvals, connection, Commands.
- **With Terminal beside open,** the second terminal keeps its own header with its own tools. The session row and the
  status bar are always about the main one, so a paste or an interrupt cannot land in the other.
- **With no session open:** Pick up where you left off, the running sessions, a card for each machine to open a shell,
  then Start an agent and New Factory outcome as ordinary buttons. New session, in the row, is the one filled button.
  The status bar gives machines online, sessions running and how many need the person.

### The list of desks

The list keeps its content and its actions. Its cards take the same dots, tints and row heights, and opening a desk is
the whole card. It has no side panel and no palette; its top bar is the usual one.

### A phone

A desk drops the site's top bar, as a session already does, and shows the panel button, name, Search, Saved commands
and ⋯, then the tabs, then a chip for each pane when a tab has more than one. The pane's own header, the band and the
toolbar row go. The chip of a pane that is not running says so. The way back to the rest of reet is at the top of the
drawer, followed by the readings, the machines, Running elsewhere and Saved commands. The status bar is not drawn.
Type in all panes stays off on a phone, as now. The key row and the command line stay.

A phone session keeps Focus mode and its two rows, which already put the terminal at about 150 px. Its drawer gains
Machines, and its ⋯ gains Commands.

### Command palette

- **Alt+Shift+P** opens it on both pages, as does pressing the top bar's Jump box there. It can be changed.
- It lists actions for the focused pane, the desk or the session, with the key of each; saved commands; and everything
  the Jump box finds: machines, desks, sessions, projects and skills. A machine gives two lines, New shell on it and
  its page. With nothing typed it starts with what is used most: Split, New shell on each machine, Search.
- An action that is not available is listed, says why and cannot be run. Choosing one calls the same code as its
  button.
- Nothing typed in it reaches the shell. Escape returns to the terminal.
- On other pages the Jump box is as it is today.

### Themes and text

- **New default for dark: Moss,** the green-black of reet's own pages. It is what Follow the app gives in the dark.
  Ember stays in the list, and a person who chose it keeps it.
- **More themes:** Dusk, Fjord and High contrast, beside Midnight, Graphite, Ember and Paper.
- **Use this look on:** All machines, or one machine. The choice covers the colour theme only. Size, spacing and
  cursor are for the browser.
- **Line spacing:** Tight 1.0 (as today), Normal 1.1, Roomy 1.3. Normal is the default.

### Scrollback

Every new shell keeps 10,000 lines. A machine starts doing so when reet on it is updated; shells already open keep the
5,000 they began with. Scrolling with the wheel or a finger reaches all of them. Earlier output goes on showing the
latest 2,000, which is a limit of the protocol. A busy shell can use up to about 10 MB more memory on its machine.

### Own shortcuts

One Keyboard shortcuts dialog, opened from ⋯ on both pages and from Appearance, has Change beside every single key:
Split right, Split down, Zoom, Type in all panes, Previous tab, Next tab, this list, Commands, Copy, Search and
Maximise. The four arrows, the digits 1 to 9 and Paste are listed and fixed: the first two are sets, and Paste is the
browser's own, which another key could only do by asking for the clipboard. A new key is taken by pressing it. A key
already in use is refused and the action that holds it is named. A key the browser or the system keeps is refused, and
it says why. Each has Reset, and there is Reset all. The Ctrl+C and Ctrl+D the shell needs cannot be taken. A stored
value that cannot be read gives the default.

### Terminal comforts

- **Links:** an `http` or `https` address printed in a terminal is underlined on hover with Ctrl or Cmd held. A click
  with the key held asks, showing the whole address, then opens a new browser tab with no link back to reet. A link a
  program hides under other text is still ignored.
- **Pattern search:** a switch in Search and in Earlier output, off at first. Search looks at the screen; Earlier
  output is where the long history is searched. A pattern that is not valid says so.
- **Session tabs:** the open tabs come back after a reload, in order. Only session IDs are kept, for each account. A
  session that has gone is dropped, and no terminal connects until its tab is chosen.

## Constraints

- Colours come from the tokens in `web/src/app.css`; terminal palettes live in `web/src/lib/terminal/themes.ts`. Sizes
  in px, no text under 14 px, 44 px targets on a coarse pointer. Light and dark, 390 px, a tablet and a desktop.
- No new dependency. The terminal library already has line height, links and pattern search.
- Terminal contrast stays at 4.5 or more, 7 or more for High contrast, checked by a test.
- The acceptance criteria already written in [the terminal audit](../../desk-terminal-ux-audit.md) hold for W-001
  (links), W-002 (tabs), W-003 (shortcuts, but for Paste), W-005 (pattern search) and W-007 (palette). W-009
  (scrollback) is met by the 10,000 lines and its setting is dropped. W-008 is met for each machine and not for each
  session, as the owner chose. The audit is updated as each lands.
- A terminal must not reconnect, lose its scrollback or change size more than once because the panel opened or the
  look changed.
- The browser suites that name today's bars are changed to the new places and keep what they prove.

## My calls, for the owner to check

1. **The palette's key is Alt+Shift+P,** not the F1 in the sketch. Programs in a terminal use F1, and Alt+Shift is
   already the family of every desk key.
2. **Pane header tints are fainter.** The owner chose tinted headers for Desks. They stay, at about a third of the
   strength, because full strength in every pane competes with the accent on the focused one.
3. **Dark terminals change from brown to green-black** for everyone who follows the app.
4. **Line spacing of 1.1 by default.** On a desk at 1440×900 a full-height pane goes from about 35 lines to about 40;
   at today's 1.0 it would be 43. Spacing above 1.0 pulls apart the borders that programs draw round their
   tables, so those characters alone are drawn taller to join up as they do today.
5. **A phone's desk has no site bar.** The drawer has the way out.
6. **Plain shells are listed under their machine,** and not in the session list.
7. **One draft pull request,** a commit for each part, in this order: the row, status bar and Moss; the side panel;
   Sessions; the palette; themes and text; shortcuts; links, pattern search and tabs; the 10,000 lines.

## Left to the builder

Component and file names, the icon for each tool, exact widths between the breakpoints, the wording of small messages
in the house style, the colours inside each new theme, and how the shared tools are passed from the terminal to each
page.
