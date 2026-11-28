## UI-AUDIT-FIXES-1: The pages say when they could not read, a slow Factory read is no longer thrown away, and a long fleet fits a screen (2026-11-28)

Stage 5 of the fixes from the whole-repo audit of 28 November 2026: the web UI. Existing look kept; no redesign.

**What changed**

- `web/src/lib/factory/Factory.svelte`: the 5 second timer no longer starts a read while one is under way. Each new read
  aborts the one before, so a controller that took longer than the timer was never read at all and the page stayed on
  "Reading the factory…". A read older than 30 seconds may still be replaced, so a hung one does not stop the page.
- `web/src/lib/terminal/TerminalWorkspace.svelte`: when the first read of Sessions fails, the page says **Your sessions
  could not be read**, with the reason and **Try again**, across the full width. It used to say "No sessions yet" and
  offer "Connect your first machine". After a first good read, a failed refresh keeps the list and the notice, as before.
- `web/src/lib/home/Home.svelte`: the stale line says when the page was last read
  ("Couldn't refresh just now. Showing what was read 28 Nov 2026, 14:02.").
- `web/src/lib/MachineFleet.svelte`: from nine machines on the page, each card's health is one line that opens
  ("Private connection · CPU 97% · memory 69% · 37 GiB disk free"). A card went from about 430 px to 227 px at 1440.
  Under nine, the page is unchanged.
- `web/src/lib/Backups.svelte`: a copy's password is asked for in the page's own dialog with the hidden password field,
  where it was a browser prompt showing it in clear. **Apply retention now** and removing a copy from a destination
  ask in the page's dialog, where they were browser confirms.
- `web/src/lib/terminal/connection.ts`, `TerminalPane.svelte`: after the browser reports the network dropped and came
  back, a terminal socket that still reads as open is replaced. Typing into a dead one was lost.
- `web/src/lib/factory/PipelineNote.svelte`: what is typed to an agent, or as the reason a stage goes back, is kept for
  the tab until it is sent or cancelled, so a sign-in that lapses does not lose it.
- `web/src/App.svelte`: the notification count is not read in a hidden tab.
- 44 px touch targets on coarse pointers for the disclosures and links the audit measured under it: Connection
  diagnostics, Agents on this machine, Encryption and recovery, All session history, and the footer links.

**Desks, from a usage review the same day**

- `web/src/lib/desks/DeskScreen.svelte`, `keys.ts`: Alt+Shift+1…9 with no such tab, and Alt+Shift+[ and ] on a desk with
  one tab, are no longer taken from the shell. They are bash's own Meta keys (`M-!`, `M-{` and so on); `docs/desks.md`
  said no desk key was a shell key, and now says which are and when the desk takes them.
- `web/src/lib/desks/NewTabDialog.svelte`: **Open it: In a new tab / Beside the focused pane**. A shell on another
  machine beside the focused pane was about seven clicks (new tab, then move the pane); it is one dialog.
  `splitPane` takes the dialog's machine and folder. Not offered on a phone, on a template, or on a full tab.
- `web/src/lib/terminal/TerminalPane.svelte`: a desk pane's terminal has 8 px of padding, so two panes side by side at
  1440 px hold 80 columns where they held 79.
- `web/src/lib/desks/DeskPane.svelte`: a phone pane names its machine (cut short if it must be), and a pane that is
  reconnecting or open elsewhere no longer takes the running status colour.
- `web/src/lib/GafferOutcome.svelte`: a work order's project that matches none or several of the person's projects is
  said to "not match exactly one"; it used to say "not one of your projects" for both.

**Checked**

- `desks` and `work-order` browser suites, with a new desks case for the beside choice and the tab chords. The dialog
  and the two-machine desk were looked at (`REET_UI_SCREENSHOTS`).

- `npm run check`: 135 test files, svelte-check 0 errors, 0 warnings.
- Looked at, built: Machines with twelve machines at 1440 light and 390 dark, folded and open; Sessions with a failed
  first read at 1440 light and 390 dark.
- Browser suites: `admin-backups` (its retention case now drives the page's dialog), `home`, `first-machine`,
  `add-machine`.

**Not done, and why**

- The New shell dialog is still titled "New tab" when **Beside the focused pane** is chosen; its button says
  **Open pane**. The suites find the dialog by that title in many places, so the title was left.
- The 80th column was not measured after the change; the padding freed 12 px where about 8.4 were needed.

- The floating Gaffer button still covers the end of a row at phone width. Marking a machine card's buttons for it to
  avoid sent it onto another card's menu button, which is worse, so that was taken out. It can be dragged and put on
  the left; fixing where it rests needs its own change to `floatingLauncher.ts`.
- Sessions and the bell still each read sessions, outcomes and desks. Handing the page's reads to the bell, as Factory
  does, risks a stale bell, and the bell is what says something is waiting; left for a change of its own.
- The terminal fix covers a drop the browser reports. A sleep that fires no `offline` event is not caught; that needs
  a heartbeat from the server.
- A lapsed sign-in still replaces the workspace. Only the Factory note is kept; other half-typed forms are not.
- "Needs a password" is still read from the server's sentence, because the server names no code for it.
- Not looked at in a browser: the Backups password dialog and the two confirm dialogs beyond the retention case, the
  Home stale line, and the touch targets on a real device.
