# Desks and Sessions as a terminal client: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Desks and Sessions share one terminal-client frame (a side panel of machines, one row of tabs and tools, a status bar), with a command palette, more to set to taste, and terminal comforts.

**Architecture:** What both pages share is pulled out of today's two pages: the tools of a terminal (`paneTools.ts`), the side panel's state (`sidePanel.svelte.ts`), the machine rows, the status bar and the palette. Each page keeps its own data and handlers and passes them in. Everything else is new small modules with plain functions under test, wired into `TerminalPane.svelte`, `DeskScreen.svelte` and `TerminalWorkspace.svelte`.

**Tech Stack:** Svelte 5 (runes), TypeScript, Vite, xterm 6, `node --test`, Playwright; Go for one tmux option.

**Spec:** [docs/superpowers/specs/2026-12-23-terminal-client-design.md](../specs/2026-12-23-terminal-client-design.md)

## Global Constraints

- At 1440×900 terminal text starts at 140 px or higher up on a desk and 150 px in a session; at 390 px, 160 px on a desk.
- Side panel 248 px at first; row 44 px; status bar 30 px; pane header 32 px; site bar 48 px on a desk and in Sessions.
- Colours only from tokens in `web/src/app.css`; terminal palettes only in `web/src/lib/terminal/themes.ts`. Sizes in px, no text under 14 px, 44 px targets on a coarse pointer.
- No new dependency. No server or protocol change but tmux `history-limit`.
- Terminal contrast 4.5 or more; 7 or more for High contrast.
- British spelling, plain words, no em dashes in UI copy, only the marks ✓ ! ✕ · … and ⋯. No other product is named in code, docs, commits or the pull request.
- `terminal/api.ts` and `lib/api.ts` import only `./inflight`.
- A terminal never reconnects or loses scrollback, and changes size at most once, because the panel opened or the look changed.
- A saved command is put on the line, not run. A link is never opened without asking.
- Never skip, retry or lengthen a timeout to get a test green. A browser suite that names a moved control is pointed at its new place and keeps what it proves.
- `docs/desk-terminal-ux-audit.md` is updated as each work item lands; `go test ./internal/desk` checks its references.

## Review Focus

1. **A machine row pressed twice, or pressed again while the machine is slow:** one shell starts, not two (Task 4).
2. **The folder last used on a machine has been deleted:** the shell opens in the home folder and says so; it does not fail with nothing started (Task 4).
3. **AltGr and layouts where Ctrl+Alt types a character:** never taken as a shortcut, and refused with the reason when recorded (Task 9).
4. **A pattern with groups, or one that can match nothing (`a*`, `^`):** the right text is marked and the page does not hang (Task 11).
5. **A look changed while several panes are open:** every pane follows at once, none reconnects, each tells its machine one new size at most (Task 8).

## Files

| New file | What it is for |
| --- | --- |
| `web/src/lib/terminal/paneTools.ts` | A terminal's tools as data: label, icon, key, why it is off, what it runs. Used by the row, the ⋯ menu and the palette. |
| `web/src/lib/terminal/PaneToolButtons.svelte` | The four tools drawn in a row. |
| `web/src/lib/terminal/StatusBar.svelte` | Machine, folder, readings, and a slot on the right. Replaces `desks/DeskTarget.svelte`. |
| `web/src/lib/terminal/sidePanel.svelte.ts` | The side panel's state, taken out of `TerminalWorkspace.svelte`. |
| `web/src/lib/terminal/machineRows.ts`, `MachineList.svelte` | The Machines section. |
| `web/src/lib/desks/DeskPanel.svelte` | A desk's side panel: Machines, Running elsewhere, Saved commands. |
| `web/src/lib/terminal/StartPage.svelte` | Sessions with nothing open. |
| `web/src/lib/terminal/palette.ts`, `CommandPalette.svelte`, `web/src/lib/shell/paletteHost.svelte.ts` | The palette and how the Jump box opens it. |
| `web/src/lib/terminal/appearance.ts` | One shared look for every open terminal. |
| `web/src/lib/terminal/shortcuts.ts`, `ShortcutsDialog.svelte` | The keys and their editor. |
| `web/src/lib/terminal/linkify.ts`, `search.ts`, `tabs.ts` | Links, pattern search, restored tabs. |

`desks/DeskToolbar.svelte` and `desks/DeskTarget.svelte` are deleted.

Each `.ts` file has a `.test.mjs` beside it. Unit tests: `cd web && node --test src/lib/terminal/<name>.test.mjs`. Browser suites: build, preview on a free port, then `REET_UI_URL=… node tests/<name>.e2e.mjs`.

---

## Part 1: the row, the status bar, pane headers and Moss

### Task 1: The shared tools and the status bar

**Files:**
- Create: `terminal/paneTools.ts`, `paneTools.test.mjs`, `PaneToolButtons.svelte`, `StatusBar.svelte`
- Modify: `terminal/TerminalPane.svelte` (`TerminalActions`), `terminal/themes.ts`, `themes.test.mjs`

**Interfaces — Produces:**

```ts
export type ToolId = 'search' | 'compose' | 'commands' | 'history' | 'earlier' | 'copy' | 'copyScreen' | 'select'
  | 'paste' | 'attach' | 'interrupt' | 'prompts' | 'skills' | 'suggested' | 'appearance'
export type PaneTool = { id: ToolId; name: string; label: string; icon: string; hint: string
  /** Why it cannot be used now, in a sentence; '' when it can. */ off: string
  pressed?: boolean; run: (opener?: HTMLElement) => void }
export function paneTools(a: TerminalActions | undefined): PaneTool[]   // in the order above
export const ROW_TOOLS: ToolId[]   // search, compose, commands, history
export const MENU_TOOLS: ToolId[]  // earlier, copy, copyScreen, select, paste, attach, interrupt, prompts, skills, suggested
```

`name` is today's accessible name (`Search`, `Compose`, `Saved commands`, `Recent history`, `Earlier output`, `Copy selection`, `Copy screen`, `Select text`, `Paste`, `Attach image`, `Interrupt shell`, `Prompts`, `Skills`, `Suggested skills`, `Appearance`), so suites and screen readers find the same names. `label` is the menu's wording from the spec.

`TerminalActions` gains `insert(command: string): void` (what `insertSaved` does), `disconnect(): void`, `maximise(): void`, `readonly maximised: boolean`, `readonly state: ConnectionState`.

`StatusBar` props: `{ host: string; dir: string; health?: MachineHealth; now: number; unavailable?: boolean; children?: Snippet }`. It keeps the region name `Terminal target and resources for <host>`, the readings, levels, Last known, Check disk space and Container view of `DeskTarget`, on one 30 px line; as it narrows the meters go, then disk and memory.

- [ ] **Step 1: Failing tests** in `paneTools.test.mjs`:

```js
test('every tool is listed once, in the row or in the menu, but for Appearance', () => {
  const ids = paneTools(live()).map(t => t.id)
  assert.deepEqual([...ROW_TOOLS, ...MENU_TOOLS, 'appearance'].toSorted(), ids.toSorted())
})
test('a pane with no terminal says why each tool is off', () => {
  for (const t of paneTools(undefined)) assert.equal(t.off, 'This pane has no terminal running.')
})
test('reading earlier output turns off what needs the live screen, and nothing else', () => {
  const off = paneTools(live({ scrollback: true })).filter(t => t.off).map(t => t.id)
  assert.deepEqual(off, ['compose', 'copyScreen', 'select', 'paste', 'interrupt'])
})
test('a shell has no skills and a machine without uploads takes no image, each with its reason', …)
test('run calls the terminal’s own action', …) // search, prompts (with its opener), history
```

  and in `themes.test.mjs`: `paletteFor('system', true)` is Moss (`#191c18` on `#e6e8dd`), `paletteFor('system', false)` is Paper, `ember` still answers Ember.
- [ ] **Step 2: Run, expect failure** (`paneTools.ts` missing; Moss missing).
- [ ] **Step 3: Implement.** Moss: background `#191c18`, foreground `#e6e8dd`, green `#98c379`, blue `#7fb3d9`, yellow `#e5c07b`, the rest from the shared ANSI set. `paletteFor` looks up by id, not position. `TerminalPane` falls back to Moss where it now falls back to `#101820`/`#dce5ef`.
- [ ] **Step 4: Run, expect pass;** `npm run check`.
- [ ] **Step 5: Commit** `Describe a terminal's tools once and add the status bar`.

### Task 2: The desk in one row

**Files:**
- Modify: `desks/DeskScreen.svelte`, `DeskTabs.svelte`, `DeskMenu.svelte`, `DeskPane.svelte`, `DeskHost.svelte`, `shell/AppShell.svelte`, `web/src/app.css`
- Delete: `desks/DeskToolbar.svelte`, `desks/DeskTarget.svelte`
- Test: `web/tests/desks.e2e.mjs`, `desks-phone.e2e.mjs`, `tablet.e2e.mjs`, `phone-dialogs.e2e.mjs`

**Interfaces — Consumes:** Task 1. **Produces:** the row's `role="toolbar"` named `Terminal tools for <pane>`; the ⋯ button and menu both named `More actions`; `DeskMenu` takes labelled groups (`<p class="label">` headings) and opens in two columns from 700 px.

Decisions:
- Row, left to right: a place for the panel button (Task 4), name switcher, tabs with +, tools, Split right, Split down, Zoom, Layout, ⋯. `tight` is true when the name's 120 px, the tabs' own widths and every tool do not fit; then Compose and Recent history are drawn in ⋯ instead.
- Theatre hides the site bar, the panel and the status bar; the row then carries an `Exit theatre view` button.
- Reopen all moves to a notice line: `N shells on this desk have stopped.` with the button.
- Save state and Type in all panes go in the status bar; the confirmation opens above it. Where the status bar is not drawn (theatre, phone) an unsaved or refused save shows today's `.mobile-save` line.
- Pane header: colour bar, name, machine, folder; tint 9 %, border 35 %; the state word is visually hidden when it is `Running`.
- Phone: `data-desk-phone` on `<html>` hides the site bar; row is back, name, Search, Saved commands, ⋯. The pane header is drawn only while renaming or logging. ⋯ gains `Pane actions…`, which opens the pane's own menu. A chip says the state when it is not running, and `Waiting` when its session waits for the person.

- [ ] **Step 1: Failing browser checks** in `desks.e2e.mjs` and `desks-phone.e2e.mjs`: `.xterm-screen` top ≤ 140 at 1440×900 and ≤ 160 at 390×844; one toolbar; every `MENU_TOOLS` name and every item of today's desk menu found in ⋯; status bar shows `Type in all panes` and `.save`; a pane that is not running shows its word; at 1024 px with eight tabs, Compose is in ⋯ and the name is at least 120 px wide.
- [ ] **Step 2: Run, expect failure.**
- [ ] **Step 3: Implement,** then point the checks that name `.dhead`, `.desk-toolbar .who`, `Desk menu`, `Earlier output` and `Appearance` at the new places.
- [ ] **Step 4: Run** `desks`, `desks-phone`, `tablet`, `phone-dialogs`, `npm run check`; expect pass.
- [ ] **Step 5: Commit** `Put a desk's tabs and tools in one row, with a status bar`.

## Part 2: the side panel

### Task 3: One side panel state for both pages

**Files:**
- Create: `terminal/sidePanel.svelte.ts`
- Modify: `terminal/TerminalWorkspace.svelte`, `panelLayout.ts` (`PANEL_DEFAULT = 248`), `panelLayout.test.mjs`, `WorkspaceSkeleton.svelte` if it repeats the width

**Interfaces — Produces:**

```ts
export class SidePanel {
  constructor(key: string)          // the saved layout's key: `reet-terminal-layout:${userId}`
  mode: PanelMode; pinned: boolean | undefined; bodyWidth: number; resizing: boolean
  readonly phone: boolean; readonly keptOpen: boolean; readonly width: number; readonly max: number
  readonly view: 'docked' | 'drawer' | 'mini' | 'closed'; readonly open: boolean
  setMode(next: PanelMode): void; toggle(): void; chevron(): PanelMode; expand(): void; togglePin(): void
  closeDrawer(): void; setWidth(px: number): void; commitWidth(px: number): void; save(): void
  measure(): void                   // on resize
}
```

- [ ] **Step 1: Failing test:** `panelLayout.test.mjs` expects 248 for a desktop with nothing saved, and a saved 280 kept.
- [ ] **Step 2: Run, expect failure. Step 3: Implement** by moving the code of `TerminalWorkspace.svelte` lines 62–130 as it is.
- [ ] **Step 4: Run** `panelLayout.test.mjs`, `loading-workspace`, `terminal-workspace`, `terminal-organisation`, `tablet`; expect pass with no change to what they prove beyond the default width.
- [ ] **Step 5: Commit** `Keep the side panel's state in one place`.

### Task 4: Machines, and a desk's side panel

**Files:**
- Create: `terminal/machineRows.ts`, `machineRows.test.mjs`, `MachineList.svelte`, `desks/DeskPanel.svelte`
- Modify: `desks/DeskScreen.svelte`, `desks/DesksPage.svelte` (passes `userId`, `nav`), `web/src/App.svelte` (passes `barTabs`), `terminal/CommandLibrary.svelte` (says when a command changed)
- Test: `web/tests/desks.e2e.mjs`, `desks-phone.e2e.mjs`

**Interfaces — Produces:**

```ts
export type MachineRow = { agentId: string; host: string; online: boolean; cpu: number | null
  /** 'offline', 'locked' or 'terminals off' when a shell cannot start; '' when it can. */ word: string
  /** The sentence said when it is pressed anyway. */ why: string
  /** Live plain shells here (or on a microVM of this machine) that are on no desk. */ shells: TerminalSession[] }
export function machineRows(machines: TerminalMachine[], vms: TerminalMachine[], sessions: TerminalSession[],
  onDesk: ReadonlySet<string>, health: HealthResponse | undefined, now: number): MachineRow[]
```

`MachineList` props: `{ rows; starting: ReadonlySet<string>; mini?: boolean; onshell(agentId); onsplit?(agentId); onfolder(agentId, opener); onagent(agentId, opener); onopen(session) }`.

Decisions: online machines first, each group in the given order. A stale reading gives no CPU figure. On a desk, a plain shell listed under its machine is not repeated in Running elsewhere. Moving one from another desk asks with `ConfirmDialog`, in the words `AddSessionDialog` uses. The drawer on a phone starts with links to the pages of the bottom bar and All desks.

- [ ] **Step 1: Failing unit tests:** online first; a locked machine's word and sentence; an agent, a chat, an ended shell and a shell on a desk are left out of `shells`; a microVM's shell is under its parent; a reading older than 90 s gives `cpu: null`.
- [ ] **Step 2: Failing browser checks:** a click on an online machine posts one create with that machine and the last-used folder and opens a tab; **two quick clicks post one create**; **a 422 `folder_unavailable` is followed by one create with no folder, and the notice `That folder is gone, so this shell opened in the home folder.`**; an offline machine posts nothing and says why; the split button adds a pane; Running elsewhere puts a waiting session first; a saved command reaches the socket without a carriage return; opening and closing the panel leaves the socket open and sends one resize; at 390 px the drawer opens from the row and its links lead away.
- [ ] **Step 3: Run, expect failure. Step 4: Implement;** `starting` holds a machine from the press until its tab is shown or refused. **Step 5: Run** `desks`, `desks-phone`, `tablet`, `machineRows.test.mjs`, `npm run check`.
- [ ] **Step 6: Commit** `Put your machines beside a desk`.

## Part 3: Sessions

### Task 5: The session screen in the same frame

**Files:**
- Modify: `terminal/TerminalWorkspace.svelte`, `sessions/SessionScreen.svelte`, `sessions/SessionTabs.svelte`, `terminal/SessionSidebar.svelte`, `terminal/TerminalPane.svelte`
- Test: `web/tests/sessions`, `sessions-phone`, `terminal-workspace`, `terminal-organisation`, `terminal-focus`, `terminal-phone`, `loading-workspace`, `chat`, `calm-session`, `control`

**Interfaces — Consumes:** Tasks 1, 3, 4. **Produces:** `TerminalPane` prop `chrome?: boolean | 'state'`. With `'state'` it draws its header only while it is not live, and its header, tools and footer while it is maximised. `SessionScreen` props `tools?: TerminalActions`, `row?: Snippet`. `SessionSidebar` prop `machinesSection?: Snippet`.

Decisions: on a phone the session keeps `chrome` true and both its rows. The terminal beside keeps `chrome` true. `Help & shortcuts`, Disconnect, Maximise and Theatre go in the session's ⋯. `Find` and the toolbar's machine + are dropped: Machines and the palette do both. The plan meters stay at the right of the tab row.

- [ ] **Step 1: Failing browser checks:** terminal text ≤ 150 px at 1440×900; one toolbar with the terminal's tools; no terminal header while live, and the header with `Continue here` when taken over; the status bar gives folder, `Approvals:` and `Live`; Machines opens a shell; a plain shell opened that way is listed under its machine after its tab is closed; a list row shows its title and, under it, machine and state; with a terminal beside open, Paste in the session row reaches the main socket only.
- [ ] **Step 2: Run, expect failure. Step 3: Implement. Step 4: Run** the suites above and `npm run check`.
- [ ] **Step 5: Commit** `Give Sessions the same frame as a desk`.

### Task 6: Sessions with nothing open

**Files:** Create `terminal/StartPage.svelte`; modify `terminal/TerminalWorkspace.svelte` (`endedView`, `startActions`); test `web/tests/terminal-workspace.e2e.mjs`, `first-session`, `terminal-start`, `open-terminal`, `empty-states`.

- [ ] **Step 1: Failing browser checks:** headings `Pick up where you left off` and `Open a shell on`; a card for each machine; one filled button on the page, `New session`; `Start an agent…` and `New Factory outcome` as ordinary buttons; status bar `N of M machines online`, `N sessions running`, `N needs you`.
- [ ] **Step 2: Run, expect failure. Step 3: Implement. Step 4: Run** the suites. **Step 5: Commit** `Start a shell from Sessions with nothing open`.

## Part 4: the command palette

### Task 7: The palette

**Files:**
- Create: `terminal/palette.ts`, `palette.test.mjs`, `CommandPalette.svelte`, `shell/paletteHost.svelte.ts`, `web/tests/terminal-palette.e2e.mjs`
- Modify: `shell/AppShell.svelte`, `desks/DeskScreen.svelte`, `terminal/TerminalWorkspace.svelte`, `web/tests/ci-terminal-ui.txt`

**Interfaces — Produces:**

```ts
export type PaletteItem = { id: string; group: 'Actions' | 'Machines' | 'Saved commands' | 'Go to'
  label: string; detail?: string; key?: string; off?: string; run: () => void }
export function paletteMatches(items: PaletteItem[], query: string, limit = 60): PaletteItem[]
export function toolItems(tools: PaneTool[], keys: Record<string, string>): PaletteItem[]
// paletteHost: { open: (() => void) | null; jump: () => Promise<JumpItem[]>; live: JumpItem[] }
```

Decisions: every word of the query must be in the label or detail; a label that starts with the query comes first, then a word that starts with it, then the rest, each in the given order. With nothing typed the given order stands: Split right, Split down, New shell on each machine, Search, then the rest. While a page sets `paletteHost.open`, the Jump box, the `/` key and the phone's search button open the palette.

- [ ] **Step 1: Failing unit tests:** words in any order match; ranking; an item that is off is still listed; an empty query keeps the order; no match gives an empty list.
- [ ] **Step 2: Failing browser suite** (W-007): Alt+Shift+P opens it on a desk and in a session; Enter runs the first match and the pane splits; an unavailable action has `aria-disabled` and its reason and does nothing; letters typed reach no socket; Escape returns focus to the terminal; a saved command arrives without a carriage return; the Jump box opens it here and is unchanged on `/skills`.
- [ ] **Step 3: Implement. Step 4: Run** both and `navigation`, `supporting-nav`, `npm run check`.
- [ ] **Step 5: Commit** `Add a command palette to Desks and Sessions`.

## Part 5: themes and text

### Task 8: One look, shown at once

**Files:**
- Create: `terminal/appearance.ts`, `appearance.test.mjs`, `web/tests/terminal-appearance.e2e.mjs`
- Modify: `terminal/themes.ts`, `themes.test.mjs`, `TerminalPane.svelte`, `TerminalAppearance.svelte`, `web/src/app.css`, `web/tests/ci-terminal-ui.txt`

**Interfaces — Produces:**

```ts
export type Spacing = 'tight' | 'normal' | 'roomy'
export const LINE_HEIGHT: Record<Spacing, number>   // 1, 1.1, 1.3
export type Look = { palette: string; font: number | null; cursor: CursorShape; spacing: Spacing
  copyOnSelect: boolean; suggest: boolean; machines: Record<string, string> }
export function readLook(get: (key: string) => string | null): Look
export const look: Writable<Look>
export function setLook(change: Partial<Look>): void          // saves what changed
export function paletteOn(l: Look, agentId: string): string   // the machine's own theme, else palette
export function fontFor(spacing: Spacing): string             // the terminal's font list
```

Today's storage keys stay; new ones are `reet-terminal-spacing` and `reet-terminal-machine-palettes`. `font: null` means the screen's default.

Decisions: a line spacing above 1 pulls apart the borders programs draw. Two `@font-face` rules in `app.css`, `reet box normal` (`size-adjust: 114%`) and `reet box roomy` (`136%`), cover only `U+2500-2590` from the local terminal font, and `fontFor` puts them first; checked in a browser, the borders join as they do at 1.0. Dusk: `#1f1b2e` `#e4def5` `#8fd6a8` `#9db4ff` `#f0c987`. Fjord: `#22303c` `#dbe6ee` `#a3cfa0` `#86bbe0` `#e6cd8f`. High contrast: black, white and bright colours of 7 or more.

- [ ] **Step 1: Failing unit tests:** a corrupt or unknown value gives the default for that setting alone; `paletteOn` prefers the machine's; choosing `All machines` for a machine removes its entry; a theme that no longer exists falls back; every palette's foreground and twelve bright and normal colours are 4.5 or more on its background, High contrast 7 or more.
- [ ] **Step 2: Failing browser suite:** with four panes open, a theme for one machine recolours its panes only; spacing changes all four at once; **no socket closes and each pane sends one resize**; a reload keeps it; with reduced motion the cursor does not blink.
- [ ] **Step 3: Implement;** `TerminalPane` follows `look` in an effect. **Step 4: Run** both, `terminal-phone`, `phone-dialogs`, `npm run check`.
- [ ] **Step 5: Commit** `Add themes, line spacing and a theme for each machine`.

## Part 6: your own shortcuts

### Task 9: Keys that can be changed

**Files:**
- Create: `terminal/shortcuts.ts`, `shortcuts.test.mjs`, `ShortcutsDialog.svelte`, `web/tests/terminal-shortcuts.e2e.mjs`
- Modify: `desks/keys.ts`, `terminal/keyboard.ts` and their tests, `TerminalPane.svelte`, `DeskScreen.svelte`, `TerminalWorkspace.svelte`, `web/tests/ci-terminal-ui.txt`

**Interfaces — Produces:**

```ts
export type ShortcutId = 'splitRight' | 'splitDown' | 'zoom' | 'typeAll' | 'closePane' | 'newTab' | 'prevTab' | 'nextTab'
  | 'commandBar' | 'keys' | 'palette' | 'copy' | 'search' | 'maximise'
export type Chord = { ctrl: boolean; alt: boolean; shift: boolean; meta: boolean; code: string }
export function defaults(mac: boolean): Record<ShortcutId, Chord>
export function readShortcuts(raw: string | null, mac: boolean): Record<ShortcutId, Chord>
export function refusal(chord: Chord, id: ShortcutId, now: Record<ShortcutId, Chord>, mac: boolean): string  // '' when it may be used
export function pressed(e: KeyboardEvent): Chord | null        // null for a lone modifier or AltGr
export function shortcutFor(e: KeyboardEvent, now: Record<ShortcutId, Chord>): ShortcutId | null
export function chordLabel(c: Chord, mac: boolean): string     // 'Alt+Shift+D'
export const shortcuts: Writable<Record<ShortcutId, Chord>>
```

Decisions: today's desk keys and Alt+Shift+M keep their places; new defaults are Alt+Shift+P (Commands), Alt+Shift+A (Type in all panes) and Alt+Shift+H (this list). A changed Copy or Search takes the place of Ctrl/Cmd+Shift+C or F; Ctrl+C with text selected goes on copying. Refused, each with its reason: no Ctrl, Alt or Cmd held; Ctrl with a letter alone (the shell's); Ctrl+Alt with anything off a Mac (it types a character on many keyboards); what the browser keeps (Ctrl or Cmd with T, N, W, Q, Tab, L, R, a digit, and with Shift T, N, W); the fixed keys; a key another action holds, named. Stored under `reet-terminal-shortcuts`.

- [ ] **Step 1: Failing unit tests:** each refusal and its sentence; a clash names its holder; corrupt JSON, an unknown id and two actions on one key give defaults; **an AltGr press is null and Ctrl+Alt+Q is refused**; labels for letters, brackets and Cmd.
- [ ] **Step 2: Failing browser suite** (W-003): Split right on a new key splits and the old key does not; Copy on a new key copies and the socket gets nothing; the dialog takes the press, not the terminal; Reset and Reset all; the palette and the row show the new key.
- [ ] **Step 3: Implement. Step 4: Run** both, `keys.test.mjs`, `keyboard` tests, `desks`, `npm run check`.
- [ ] **Step 5: Commit** `Let people change the desk and terminal keys`.

## Part 7: links, pattern search and tabs

### Task 10: Web links

**Files:** Create `terminal/linkify.ts`, `linkify.test.mjs`, `web/tests/terminal-links.e2e.mjs`; modify `TerminalPane.svelte`, `ci-terminal-ui.txt`.

**Interfaces — Produces:** `linksIn(rows: { text: string; wrapped: boolean }[], y: number): { url: string; from: { row: number; col: number }; to: { row: number; col: number } }[]`.

- [ ] **Step 1: Failing unit tests:** `https://example.test/a?b=1` found whole; a full stop, comma or closing bracket after it left out, a balanced bracket kept; joined over two rows and never three; `ftp:`, `javascript:` and a bare host ignored.
- [ ] **Step 2: Failing browser suite** (W-001): nothing on a plain click; with Ctrl held it is underlined and a click asks with the whole address, naming the host it really opens for `https://bank.test@evil.test/`; confirming opens a tab with no opener; an OSC 8 link is not a link; nothing opens while reading earlier output.
- [ ] **Step 3: Implement** with `registerLinkProvider` and `ConfirmDialog`; Cmd on a Mac, Ctrl elsewhere. **Step 4: Run. Step 5: Commit** `Open web links from a terminal after asking`.

### Task 11: Pattern search

**Files:** Create `terminal/search.ts`, `search.test.mjs`, `web/tests/terminal-search.e2e.mjs`; modify `TerminalPane.svelte`, `OutputScrollback.svelte`, `ci-terminal-ui.txt`.

**Interfaces — Produces:** `patternError(query: string): string`; `segments(text: string, query: string, pattern: boolean): { text: string; hit: boolean }[]`.

- [ ] **Step 1: Failing unit tests:** `^error:` finds one line; `(a)(b)` marks `ab` once; **`a*` and `^` return without a zero-length hit**; `[` is literal with the switch off and `That pattern is not valid.` with it on.
- [ ] **Step 2: Failing browser suite** (W-005): the switch is off at first, in both places; `1 / 3` then `2 / 3`; an invalid pattern says so and the terminal is unchanged.
- [ ] **Step 3: Implement. Step 4: Run. Step 5: Commit** `Search a terminal by pattern`.

### Task 12: Session tabs after a reload

**Files:** Create `terminal/tabs.ts`, `tabs.test.mjs`, `web/tests/terminal-tabs.e2e.mjs`; modify `TerminalWorkspace.svelte`, `ci-terminal-ui.txt`.

**Interfaces — Produces:** `readTabs(raw: string | null): string[]` (at most eight, no repeats); `tabsKey(userId: number): string` (`reet-session-tabs:<id>`). Kept in `sessionStorage`, so two windows keep their own tabs, as a desk's shown tab does.

- [ ] **Step 1: Failing unit tests:** junk, a repeat and a ninth.
- [ ] **Step 2: Failing browser suite** (W-002): three tabs come back in order after a reload; only the session in the address opens a socket; a session that has gone is dropped; an account that lost terminal access writes nothing; stored text holds IDs only.
- [ ] **Step 3: Implement. Step 4: Run. Step 5: Commit** `Keep session tabs after a reload`.

## Part 8: 10,000 lines

### Task 13: Every new shell keeps 10,000 lines

**Files:** Modify `internal/terminalhost/layout.go:150`, `manager_tmux.go:72`, `layout_test.go:50`; test in `internal/terminalhost`.

- [ ] **Step 1: Failing test:** the config holds `history-limit 10000`, and the options set on a running tmux server at start include `set-option -g history-limit 10000`, so a machine updated without its shells ending gives new shells the longer history.
- [ ] **Step 2: Run** `go test ./internal/terminalhost`, expect failure. **Step 3: Implement. Step 4: Run, expect pass. Step 5: Commit** `Keep 10,000 lines in every new shell`.

## Part 9: the desk list, the words and the check

### Task 14: Finish

**Files:** `desks/DeskList.svelte`; `docs/desks.md`, `docs/terminal-workspace.md`, `docs/desk-terminal-ux-audit.md`; `changelog.d/terminal-client.md`, `command-palette.md`, `terminal-looks.md`, `terminal-shortcuts.md`, `terminal-comforts.md`, `terminal-history.md`; `docs/handoffs/log/TERMINAL-CLIENT-1.md`.

- [ ] **Step 1:** Desk cards open from the whole card, with the frame's dots, tints and heights; a check in `desks.e2e.mjs`.
- [ ] **Step 2:** Docs, audit (W-001, W-002, W-003, W-005, W-007, W-008, W-009 and the inventory rows they change), fragments, handoff. `go test ./internal/desk` passes.
- [ ] **Step 3:** `npm run check`, `npm run build`, every suite in `ci-terminal-ui.txt` and the terminal, chat and sessions suites outside it, `go vet ./...`, `go test ./internal/terminalhost ./internal/desk ./internal/api`.
- [ ] **Step 4:** Screenshots of both pages, light and dark, 1440 and 390 px, compared with the mock-up; the three heights measured and written in the handoff.
- [ ] **Step 5:** Commit, push, open one draft pull request, watch it.
