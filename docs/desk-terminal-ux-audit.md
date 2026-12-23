# Desk terminal UX audit

**Status:** internal audit, 30 November 2026. Baseline commit `f329140e`. On 23 December 2026 the work in W-001, W-002, W-003, W-005, W-007, W-008 and W-009 was done; the inventory and the matrix describe reet since then, and the gaps and work items keep their original words with a **Done** line.
**Scope:** the browser terminal used by the Sessions screen and Desks, including its pane, tab, keyboard, search, clipboard, appearance and session-persistence behaviour.
**Deliverable:** this document only. It records evidence, gaps and a prioritised work-off plan. It changes no application or test code, except the check in `internal/desk/audit_doc_test.go` that keeps this document honest.

The compared products are named by role in this document. `AGENTS.md` forbids naming products reet was compared with in repository documentation, commits and comments, so the role labels below replace their names and the source list with links and access dates is held in the design record outside this repository. The role labels are stable for this audit:

| Role | What it represents |
| --- | --- |
| S | Primary SSH and session-management benchmark |
| C | Closest cross-platform SSH client |
| E | Terminal emulator benchmark for interaction and rendering |
| M | macOS terminal benchmark for search, selection and keyboard behaviour |
| T | Multiplexer benchmark for panes and session persistence |

## Contents

- [1. Scope, comparison set and method](#1-scope-comparison-set-and-method)
- [2. Capability inventory](#2-capability-inventory)
- [3. Feature matrix](#3-feature-matrix)
- [4. Gap summary](#4-gap-summary)
- [5. P0/P1/P2 work-off plan](#5-p0p1p2-work-off-plan)
- [6. Independent implementation streams](#6-independent-implementation-streams)
- [7. Product decisions and out-of-repository constraints](#7-product-decisions-and-out-of-repository-constraints)

## 1. Scope, comparison set and method

### What was compared

- reet's Sessions screen and Desks terminal, at the baseline commit in the heading.
- S for saved hosts, workspaces, split sessions, broadcast input, snippets and cross-device sync.
- C for tabs, split panes, configurable shortcuts, connection management and paste behaviour.
- E for scrollback, copy mode, quick select, hyperlinks, shell integration, multiplexing and image protocols.
- M for find-on-page, regex search, copy mode, paste history, smart selection, shell integration and global search.
- T for panes, windows, sessions, detach and reattach, copy mode and synchronised input.

### Method and evidence rules

1. A capability is `Present`, `Partial` or `Not found in repo` for reet. `Present` needs a verified code reference, not documentation alone.
2. Competitor values are `Present`, `Partial`, `Absent` or `Not verified`. `Absent` is used only when the vendor documentation says the product does not offer it; an unread page or a missing search hit is `Not verified`.
3. A competitor `Absent` never becomes a reet gap. A gap needs evidence inside reet: a missing capability, a verified limitation, or a documented compromise.
4. The vendor documentation for S, C, E, M and T was read on 30 November 2026. Claims in the matrix are limited to what those official pages say. Source URLs and the exact access notes are in the design record because of the naming rule above.
5. Code references use `path` (`symbol`). The audit check verifies that the file exists and that the symbol is in it.

### Out of scope

Native mobile applications, hosted credential sync, proprietary-service parity, SFTP, port forwarding, jump-host management and terminal graphics protocols are not presented as implementable repository work. They are recorded as product questions in section 7 so they are not mistaken for inferred gaps.

## 2. Capability inventory

| ID | Capability | Status | Code reference | Documentation | Limitations and evidence |
| --- | --- | --- | --- | --- | --- |
| C-001 | Start a shell on a chosen machine and folder | Present | `web/src/lib/terminal/api.ts` (`createTerminal`) | `docs/terminal-workspace.md` | The browser asks the controller; a machine that does not answer keeps a retry operation and never starts a second shell. |
| C-002 | Attach, detach and reconnect one browser connection | Present | `web/src/lib/terminal/connection.ts` (`TerminalConnection`) | `docs/terminal-workspace.md` | Input is paused while disconnected and never replayed. A second attachment asks to take over. |
| C-003 | Keep a shell running when the browser closes | Present | `internal/terminalhost/manager.go` (`new-session`) | `docs/terminal-workspace.md` | The machine's multiplexer owns the shell. The registry keeps ended sessions for seven days and prunes old ones. |
| C-004 | List sessions across machines, filter and group | Present | `web/src/lib/terminal/api.ts` (`terminalSessions`) | `docs/terminal-workspace.md` | Search covers title, agent, model, branch, project and machine. Viewers get no terminal data. |
| C-005 | Reopen a desk pane in its last folder and with its own history | Present | `web/src/lib/desks/DeskScreen.svelte` (`reopen`) | `docs/desks.md` | Needs `desk-shell-v1`; shells other than bash and zsh keep the folder but not their own history. |
| C-006 | Session tabs in the workspace | Present | `web/src/lib/terminal/tabs.ts` (`readTabs`) | `docs/terminal-workspace.md` | At most eight tabs. The session ids are kept for the browser tab, so a reload brings the strip back; no terminal connects until its tab is chosen. |
| C-007 | Split panes, zoom, presets, swap and move | Present | `web/src/lib/desks/tree.ts` (`MAX_PANES`) | `docs/desks.md` | A tab holds at most nine panes and needs 20 columns by 8 rows per pane. |
| C-008 | Drag a separator or a pane | Present | `web/src/lib/desks/SplitArea.svelte` (`roomFor`) | `docs/desks.md` | A drag is saved once, on release. Keyboard moves the separator in 2% steps. |
| C-009 | Type into every pane at once | Present | `web/src/lib/desks/DeskScreen.svelte` (`typeInAll`) | `docs/desks.md` | Desk only. Each pane receives the same input through its own live terminal; disconnected panes get nothing. |
| C-010 | Terminal emulation with mouse, Unicode and IME | Present | `web/src/lib/terminal/TerminalPane.svelte` (`new Terminal`) | `docs/terminal-workspace.md` | xterm.js provides emulation. The repository has no separate IME or font-shaping test. |
| C-011 | Scrollback | Present | `internal/terminalhost/layout.go` (`historyLimit`) | `docs/terminal-workspace.md` | 10,000 lines on the machine for a shell started since this change, 5,000 for an older one. There is no setting. The read-only earlier-output sheet reads up to 2,000 lines or 256 KiB. |
| C-012 | Search the live buffer | Present | `web/src/lib/terminal/search.ts` (`PatternFinder`) | `docs/terminal-workspace.md` | Plain text by default, case-insensitive, with `n / total`. A switch reads the query as a pattern, a line at a time; an invalid one says so. At most 1,000 matches are marked. |
| C-013 | Search the saved earlier output | Present | `web/src/lib/terminal/OutputScrollback.svelte` (`terminalHistory`) | `docs/terminal-workspace.md` | Plain text or a pattern, with a match counter. The snapshot does not update until Refresh. |
| C-014 | Copy, paste and copy-on-select | Present | `web/src/lib/terminal/paste.ts` (`pasteNeedsReview`) | `docs/terminal-workspace.md` | Paste is reviewed when it is large, has control characters, or can execute without bracketed paste. Copy-on-select is off by default. |
| C-015 | Copy a screen, the last lines or all output | Present | `web/src/lib/terminal/copy.ts` (`selectionText`) | `docs/terminal-workspace.md` | The select-text sheet is capped at 2,000 lines and 256 KiB so a huge buffer never enters the page at once. |
| C-016 | Agent clipboard writes behind a gesture | Present | `web/src/lib/terminal/osc52.ts` (`parseOsc52`) | `docs/terminal-workspace.md` | OSC 52 is parsed and gated by a fresh gesture or an explicit Copy it. Queries, reads and empty writes do nothing. |
| C-017 | Clickable hyperlinks | Partial | `web/src/lib/terminal/linkify.ts` (`linksIn`) | `docs/terminal-workspace.md` | An `http` or `https` address opens with Ctrl or Cmd held and after a question that names the site. OSC 8 is still consumed and ignored, and an address over more than two rows is not offered. |
| C-018 | Shell integration and prompt marks | Not found in repo | `web/src/lib/desks/CommandBar.svelte` (`suggest`) | `docs/desks.md` | No OSC 7 or OSC 133 handling. The desk command bar has its own field because, as the code comment says, a real shell does not tell reet what is on its prompt. |
| C-019 | Quick select or command palette | Present | `web/src/lib/terminal/CommandPalette.svelte` (`paletteMatches`) | `docs/terminal-workspace.md` | One palette on desks and in Sessions runs the terminal's tools, desk actions, machines, sessions, desks, saved commands and pages. There is no quick select of text on the screen. |
| C-020 | Global search across open sessions | Not found in repo | `web/src/lib/terminal/TerminalWorkspace.svelte` (`openTabs`) | `docs/terminal-workspace.md` | Search filters the session list. No action searches the output of several sessions. |
| C-021 | Configurable keyboard shortcuts | Present | `web/src/lib/terminal/shortcuts.ts` (`setShortcut`) | `docs/desks.md` | Copy, search, maximise, the palette and the desk keys can be changed, per browser. The arrows, the digits and paste are fixed. |
| C-022 | Terminal appearance | Present | `web/src/lib/terminal/themes.ts` (`terminalPalettes`) | `docs/terminal-workspace.md` | Eight themes plus follow-app, for all machines or one machine; text size 10 to 22 px, line spacing, cursor shape and copy-on-select for the browser. |
| C-023 | Contrast and reduced motion | Present | `web/src/lib/terminal/TerminalPane.svelte` (`minimumContrastRatio`) | `docs/terminal-workspace.md` | xterm uses a 4.5 minimum contrast ratio; the cursor stops blinking when reduced motion is requested. |
| C-024 | Touch scrolling and on-screen keys | Present | `web/src/lib/terminal/scrolling.ts` (`terminalScrolling`) | `docs/terminal-workspace.md` | Vertical drags become wheel events; the on-screen key tray has modifiers, arrows and F1 to F12. Touch targets are 44 px on coarse pointers. |
| C-025 | Compose, commands, prompts and history | Present | `web/src/lib/terminal/TerminalCompose.svelte` (`composeText`) | `docs/terminal-workspace.md` | Compose sends one paste. Commands are saved snippets. Prompts insert text. History reads the shell's own history. |
| C-026 | Command bar inside a desk pane | Present | `web/src/lib/desks/CommandBar.svelte` (`suggest`) | `docs/desks.md` | Suggestions only fill the field; Enter or Run sends. Folder completion is best effort. |
| C-027 | Answer an agent's terminal question | Present | `web/src/lib/terminal/terminalQuestion.ts` (`nextTap`) | `docs/terminal-workspace.md` | Options are read off the screen as untrusted text. A destructive or truncated option needs a second tap. |
| C-028 | Log a pane's output to a file | Present | `internal/terminalbroker/pane_log.go` (`PaneLog`) | `docs/desks.md` | The file stays on the machine. The controller learns its path and size, not its contents; there is no read or replay view. |
| C-029 | Attention, bell and waiting state | Present | `internal/terminalhost/attention.go` (`readAttentionWithEnv`) | `docs/terminal-workspace.md` | Attention comes from terminal activity, a bell or a question and is coalesced. |
| C-030 | Desk tabs, save, templates and conflict handling | Present | `web/src/lib/desks/api.ts` (`patchDesk`) | `docs/desks.md` | Saves are versioned and merged; a save over 64 KiB is refused before it is made. |
| C-031 | Panel modes, width and persistence | Present | `web/src/lib/terminal/panelLayout.ts` (`readLayout`) | `docs/terminal-workspace.md` | Full, mini and closed, saved per account in this browser. A phone always gets the drawer. |
| C-032 | Theatre view and maximise | Present | `web/src/lib/terminal/TerminalWorkspace.svelte` (`theatre`) | `docs/terminal-workspace.md` | Theatre hides the site and pane chrome. Maximise fills the viewport with one pane. |
| C-033 | Desk document validation | Present | `internal/desk/doc.go` (`Validate`) | `docs/desks.md` | Limits: 20 tabs, 9 panes, 80-character names, no control, format or line-separator characters. |
| C-034 | Remote image upload into a terminal | Present | `web/src/lib/terminal/upload.ts` (`validateImage`) | `docs/terminal-workspace.md` | PNG, JPEG, GIF and WebP up to 5 MiB each and 20 images. This is a file upload for an agent, not terminal graphics. |
| C-035 | Session recording or replay | Not found in repo | `web/src/lib/terminal/api.ts` (`paneLog`) | `docs/desks.md` | Pane logs are files on the machine. reet cannot read them back, seek in them or replay them. |
| C-036 | SFTP or port forwarding | Not found in repo | `web/src/lib/terminal/TerminalWorkspace.svelte` (`openTabs`) | `docs/terminal-workspace.md` | A shell session only. No file browser and no forwarding UI. Product question Q-3. |

## 3. Feature matrix

`Not verified` means the vendor page was not read for that cell or did not settle it. It is not a claim of absence. reet uses `Absent` where the inventory says `Not found in repo`.

| Capability | reet | S | C | E | M | T |
| --- | --- | --- | --- | --- | --- | --- |
| Saved hosts and connection profiles | Partial | Present | Present | Partial | Partial | Not verified |
| Cross-device sync of settings and hosts | Partial | Present | Not verified | Not verified | Not verified | Not verified |
| Tabs | Present | Present | Present | Present | Present | Present |
| Split panes | Present | Present | Present | Present | Present | Present |
| Broadcast input to panes | Present | Present | Not verified | Not verified | Not verified | Present |
| Detach and reattach a running session | Present | Not verified | Not verified | Present | Partial | Present |
| Scrollback | Present | Not verified | Partial | Present | Present | Present |
| Live buffer search | Present | Not verified | Not verified | Partial | Present | Present |
| Regex search | Present | Not verified | Not verified | Not verified | Present | Not verified |
| Global search across sessions | Absent | Not verified | Not verified | Not verified | Present | Not verified |
| Copy, paste and paste review | Present | Not verified | Present | Present | Present | Present |
| Clickable hyperlinks | Partial | Not verified | Not verified | Present | Present | Not verified |
| Shell integration and prompt marks | Absent | Not verified | Not verified | Present | Present | Not verified |
| Quick select or command palette | Present | Not verified | Not verified | Present | Present | Not verified |
| Saved commands or snippets | Present | Present | Not verified | Not verified | Present | Partial |
| Configurable shortcuts | Present | Not verified | Present | Present | Present | Present |
| Session logs | Partial | Present | Partial | Not verified | Present | Partial |
| Terminal themes and font settings | Present | Not verified | Present | Present | Present | Present |
| Inline images or graphics protocol | Partial | Not verified | Not verified | Present | Present | Partial |
| On-screen keys on touch devices | Present | Present | Not verified | Not verified | Not verified | Not verified |
| Accessible terminal screen reader mode | Partial | Not verified | Not verified | Not verified | Not verified | Not verified |

## 4. Gap summary

No P0 gap was found. The existing terminal path is careful about pasted control characters, disconnected input, clipboard writes, oversize output and desk conflicts; the audit did not find a security, data-loss, corrupted-input or blocked-core-workflow fault in this scope.

G-001, G-002, G-003, G-005, G-007, G-008 and G-009 are closed (see the **Done** line of the linked work item). G-004, G-006 and G-010 are open.

| ID | Priority | User impact | Evidence | Code area | Effort | Risk | Linked work |
| --- | --- | --- | --- | --- | --- | --- | --- |
| G-001 | P1 | A URL printed by a command cannot be opened from the terminal, so people copy it by hand or fall back to another client. | OSC 8 is consumed and ignored and no URL detector exists (C-017). | Terminal pane and a new linkifier | M | High: a terminal prints untrusted text, so automatic opening or an unbounded linkifier could be abused. | W-001 |
| G-002 | P1 | A reload loses the open-session tab strip even though the shells keep running, so returning to several sessions costs several navigations. | Tabs are in memory only (C-006). | Workspace tabs | S | Low: store ids, not terminal bytes, and revalidate against the session list. | W-002 |
| G-003 | P1 | People who use a different keyboard layout, an assistive device or a muscle-memory shortcut set cannot change copy, paste, search or desk keys. | Fixed chords (C-021). | Keyboard handling in terminal and desk | M | Medium: a bad binding can shadow a shell key; validation and reset are required. | W-003 |
| G-004 | P1 | There is no prompt or command boundary, so jumping to the previous prompt, copying one command and knowing whether a command succeeded are not possible from the terminal alone. | No OSC 7 or OSC 133 handling (C-018). | Terminal protocol, machine host and pane | L | High: needs a negotiated feature and must not break older machines. | W-004 |
| G-005 | P2 | Live search cannot say how many matches exist or accept a pattern, which slows work in long agent output. | Search addon is plain text and the form only says "No matches" (C-012). | Terminal pane search | S | Low: addon support is local; keep plain text as the default. | W-005 |
| G-006 | P2 | Finding a phrase across several sessions means opening each session and searching it. | The session list search filters metadata only (C-020). | Workspace and session API | M | Medium: output is not held in the controller, so this needs a bounded server-side read. | W-006 |
| G-007 | P2 | There is no single keyboard entry point for terminal actions; Commands, Prompts, History and appearance are separate drawers. | No palette (C-019). | Workspace and terminal actions | M | Low: a palette over existing actions changes no terminal bytes. | W-007 |
| G-008 | P2 | A person with several kinds of session cannot keep a different palette or text size for each; the choice is per browser. | Appearance is stored in local storage (C-022). | Terminal appearance | S | Low: per-session keys extend the existing browser preference. | W-008 |
| G-009 | P2 | Five thousand lines is either too little for a long build or too much for a small phone, and there is no setting. | `scrollback:5000` is fixed (C-011). | Terminal pane | S | Low: xterm resizes its buffer; the earlier-output sheet is already capped separately. | W-009 |
| G-010 | P2 | A pane log can be switched on but cannot be read, searched or replayed in reet. | Pane log exposes state only (C-035). | Desk pane and machine protocol | L | Medium: logs can be large and contain secrets, so reading them needs a cap and access checks. | W-010 |

## 5. P0/P1/P2 work-off plan

P0 means security, data loss, corrupted input or a blocked core workflow. P1 means common-workflow or accessibility friction. P2 means polish and advanced parity.

### P0

None.

### P1

### W-001: Make terminal links deliberate and safe

- **Done, 23 December 2026:** as described, with the marks and the question in the terminal pane.
- **Gaps:** G-001.
- **Behaviour:** Detect absolute `http` and `https` URLs in the rendered terminal and open one only after a deliberate gesture and confirmation. Continue to ignore OSC 8 sequences from programs. Do not auto-open, do not rewrite terminal output and do not send a URL to a machine.
- **Owned files:** `web/src/lib/terminal/linkify.ts` (new), `web/src/lib/terminal/linkify.test.mjs` (new), `web/src/lib/terminal/TerminalPane.svelte`, `web/tests/terminal-links.e2e.mjs` (new).
- **Depends on:** nothing.
- **Acceptance criteria:**
  - **Given** a terminal buffer containing `https://example.test/a?b=1`, **when** the person hovers it with the modifier held, **then** the link is marked and one confirmation names the full destination before the browser opens it.
  - **Given** a program emits an OSC 8 link, **when** the sequence arrives, **then** it is consumed without creating a clickable link.
  - **Given** a link is truncated or wraps across rows, **when** the detector joins it, **then** it never spans more than two rows and never includes a trailing punctuation mark that is not part of the URL.
  - **Given** a terminal that is not live or a scrollback sheet is open, **when** a link is activated, **then** nothing opens.
- **Verification:** run `cd web && npm run test` for `linkify.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-links.e2e.mjs`.

### W-002: Restore the open-session tab strip after reload

- **Done, 23 December 2026:** as described, kept in session storage, so for the browser tab and not across windows.
- **Gaps:** G-002.
- **Behaviour:** Store the ids of the open sessions for the signed-in account and restore only those that still exist and are readable. Never store terminal output, drafts, titles or tokens. A missing id is dropped without an error. The current session stays in the address.
- **Owned files:** `web/src/lib/terminal/tabs.ts` (new), `web/src/lib/terminal/tabs.test.mjs` (new), `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/tests/terminal-tabs.e2e.mjs` (new).
- **Depends on:** nothing.
- **Acceptance criteria:**
  - **Given** three open session tabs, **when** the page reloads, **then** the same three tabs return in the same order and no terminal is attached until one is selected.
  - **Given** a stored tab names a session that is gone, **when** the page loads, **then** that tab is dropped and the others still open.
  - **Given** a viewer or a signed-out visitor, **when** the page loads, **then** nothing is read or written.
  - **Given** the ninth session is opened, **when** the list is saved, **then** the oldest tab is dropped first, as before.
- **Verification:** run `cd web && npm run test` for `tabs.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-tabs.e2e.mjs`.

### W-003: Let people remap terminal and desk shortcuts

- **Done, 23 December 2026:** as described, in a **Keyboard shortcuts** dialog that Appearance and the desk menu open. Paste keeps its own keys, because the browser gives the clipboard only to its own paste event.
- **Gaps:** G-003.
- **Behaviour:** Add a shortcut editor to Appearance for copy, paste, search, maximise and the desk keys. Refuse a binding that reserves a browser or operating-system chord or that collides with another reet binding. Offer Reset. Keep the shell's own keys when the editor is not open.
- **Owned files:** `web/src/lib/terminal/shortcuts.ts` (new), `web/src/lib/terminal/shortcuts.test.mjs` (new), `web/src/lib/terminal/keyboard.ts`, `web/src/lib/terminal/TerminalPane.svelte`, `web/src/lib/terminal/TerminalAppearance.svelte`, `web/src/lib/desks/DeskScreen.svelte`, `web/tests/terminal-shortcuts.e2e.mjs` (new).
- **Depends on:** nothing.
- **Acceptance criteria:**
  - **Given** a person sets Copy to a new chord, **when** that chord is pressed in a live terminal with a selection, **then** the selection is copied and the shell receives nothing.
  - **Given** the new chord is already used by another reet action, **when** it is saved, **then** the editor refuses it and says which action holds it.
  - **Given** a saved binding is corrupt, **when** the page loads, **then** the defaults are used and nothing throws.
  - **Given** the editor is open, **when** a shortcut is pressed, **then** the terminal does not receive it.
- **Verification:** run `cd web && npm run test` for `shortcuts.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-shortcuts.e2e.mjs`.

### W-004: Add opt-in shell integration marks

- **Gaps:** G-004.
- **Behaviour:** Negotiate a new machine feature for prompt, command-start and command-end marks. When the feature is present, the shell wrapper emits marks that the browser uses for previous and next prompt, copy the current command, and exit status. A machine without the feature behaves exactly as today. The shell never receives reet-only bytes.
- **Owned files:** `internal/terminalproto/` (feature constant and message), `internal/terminalhost/` (shell wrapper and mark reader), `internal/terminalagent/agent.go`, `internal/terminalbroker/broker.go`, `web/src/lib/terminal/marks.ts` (new), `web/src/lib/terminal/marks.test.mjs` (new), `web/src/lib/terminal/TerminalPane.svelte`, `web/tests/terminal-marks.e2e.mjs` (new).
- **Depends on:** Stream A. W-001, W-003, W-005, W-008 and W-009 all edit `TerminalPane.svelte`, which Stream A owns, so this work must be sequenced after Stream A completes.
- **Acceptance criteria:**
  - **Given** a machine that negotiated the mark feature, **when** a command runs and exits, **then** the pane can move to the previous and next prompt and shows the exit status for the finished command.
  - **Given** a machine without the feature, **when** a shell starts, **then** no wrapper is installed, no extra bytes are sent and every current command still works.
  - **Given** output contains a forged mark sequence from a program, **when** it is parsed, **then** only the wrapper's authenticated framing is accepted and the forged mark is ignored.
  - **Given** a person copies the current command, **when** the command contains multiple lines, **then** the copy uses the existing paste review before anything is sent.
- **Verification:** run `go test ./internal/terminalproto ./internal/terminalhost ./internal/terminalagent ./internal/terminalbroker`; run `cd web && npm run test` for `marks.test.mjs`; run the real-machine check in `docs/ui-verification.md` that starts a shell and reads a prompt mark.

### P2

### W-005: Show a match count and optional regex in live search

- **Done, 23 December 2026:** as described, in the live search and in Earlier output.
- **Gaps:** G-005.
- **Behaviour:** Show `n / total` in the live search form and add a Regex switch that is off by default. An invalid pattern says so and matches nothing; it never throws. Keep case-insensitive plain text as the default.
- **Owned files:** `web/src/lib/terminal/search.ts` (new), `web/src/lib/terminal/search.test.mjs` (new), `web/src/lib/terminal/TerminalPane.svelte`, `web/tests/terminal-search.e2e.mjs` (new).
- **Depends on:** nothing.
- **Acceptance criteria:**
  - **Given** three matches, **when** search opens, **then** the form says `1 / 3` and Next moves to `2 / 3`.
  - **Given** regex is on and the pattern is `^error:`, **when** the buffer has one matching line, **then** exactly that line is found.
  - **Given** an invalid regex, **when** it is typed, **then** the form says the pattern is invalid and the terminal is unchanged.
  - **Given** regex is off and the query contains `[`, **when** it is searched, **then** it is treated as literal text.
- **Verification:** run `cd web && npm run test` for `search.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-search.e2e.mjs`.

### W-006: Search the output of several sessions

- **Gaps:** G-006.
- **Behaviour:** Add a workspace search that asks each running session's machine for a bounded read of its saved output and returns matching lines with the session id, title and line number. Cap the work per session and the total results. A machine that is offline is listed as not searched, not as no match.
- **Owned files:** `internal/api/terminal_search.go` (new), `internal/api/terminal_search_test.go` (new), `internal/terminalbroker/search.go` (new), `internal/terminalbroker/search_test.go` (new), `web/src/lib/terminal/globalSearch.ts` (new), `web/src/lib/terminal/globalSearch.test.mjs` (new), `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/tests/terminal-global-search.e2e.mjs` (new).
- **Depends on:** Stream B. W-002 and W-007 edit `TerminalWorkspace.svelte`, which Stream B owns, so this work must be sequenced after Stream B completes.
- **Acceptance criteria:**
  - **Given** two running sessions, one with a matching line, **when** the workspace search runs, **then** the result names that session and line and opening it selects the session at that output.
  - **Given** a machine that is offline, **when** the search runs, **then** its sessions are marked not searched and the other results still show.
  - **Given** a session whose log is at its size cap, **when** it is searched, **then** the answer says the read is partial.
  - **Given** a viewer, **when** the search is requested, **then** it is refused with the same access rule as the session list.
- **Verification:** run `go test ./internal/api ./internal/terminalbroker`; run `cd web && npm run test` for `globalSearch.test.mjs`; run `cd web && npm run build` and `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-global-search.e2e.mjs`.

### W-007: Add a command palette for terminal actions

- **Done, 23 December 2026:** as described, and it replaces Jump on a desk and in Sessions.
- **Gaps:** G-007.
- **Behaviour:** One keyboard-first palette lists the existing terminal and desk actions with their current shortcut and disabled reason. Choosing an action runs the same handler as the toolbar. The palette never sends terminal bytes of its own.
- **Owned files:** `web/src/lib/terminal/palette.ts` (new), `web/src/lib/terminal/palette.test.mjs` (new), `web/src/lib/terminal/CommandPalette.svelte` (new), `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/tests/terminal-palette.e2e.mjs` (new).
- **Depends on:** nothing.
- **Acceptance criteria:**
  - **Given** a live terminal, **when** the palette opens, **then** typing a command name filters actions and Enter runs the focused one.
  - **Given** an action is unavailable, **when** it appears, **then** its disabled reason is read out and it cannot run.
  - **Given** the palette is open in a terminal, **when** a letter is typed, **then** the shell receives nothing.
  - **Given** Escape, **when** pressed, **then** focus returns to the terminal without changing the shell.
- **Verification:** run `cd web && npm run test` for `palette.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-palette.e2e.mjs`.

### W-008: Keep appearance per session or profile

- **Done, 23 December 2026:** a theme can be chosen for one machine instead of one session, because a machine is what people want to tell apart. Text size, spacing and cursor stay per browser.
- **Gaps:** G-008.
- **Behaviour:** Let the existing appearance controls save to the current session or to a named terminal profile, with the browser default as the fallback. The choice is local to this browser. Invalid stored profiles fall back without an error.
- **Owned files:** `web/src/lib/terminal/appearance.ts` (new), `web/src/lib/terminal/appearance.test.mjs` (new), `web/src/lib/terminal/TerminalPane.svelte`, `web/src/lib/terminal/TerminalAppearance.svelte`, `web/tests/terminal-appearance.e2e.mjs` (new).
- **Depends on:** nothing.
- **Acceptance criteria:**
  - **Given** a session with a saved profile, **when** it opens, **then** it uses that profile and another session keeps the default.
  - **Given** a saved profile is corrupt, **when** the session opens, **then** the default is used and the pane still connects.
  - **Given** a profile is deleted, **when** its sessions open, **then** they fall back to the browser default.
  - **Given** reduced motion, **when** a profile is chosen, **then** the cursor still does not blink.
- **Verification:** run `cd web && npm run test` for `appearance.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-appearance.e2e.mjs`.

### W-009: Make scrollback size a setting

- **Done, 23 December 2026:** the owner chose 10,000 lines for every new shell in place of a setting. The limit that counts is the machine's, not the browser's, so it is set there. `web/tests/terminal-scrollback.e2e.mjs` was not written.
- **Gaps:** G-009.
- **Behaviour:** Offer 1,000, 5,000, 10,000 and 25,000 lines in Appearance, defaulting to 5,000. A stored value outside the set falls back. The earlier-output sheet keeps its separate server-side cap.
- **Owned files:** `web/src/lib/terminal/appearance.ts` (new, shared with W-008), `web/src/lib/terminal/appearance.test.mjs` (new, shared with W-008), `web/src/lib/terminal/TerminalPane.svelte`, `web/src/lib/terminal/TerminalAppearance.svelte`, `web/tests/terminal-scrollback.e2e.mjs` (new).
- **Depends on:** W-008, because both edit the same appearance files; sequence this after W-008.
- **Acceptance criteria:**
  - **Given** the default, **when** a terminal opens, **then** it keeps 5,000 lines.
  - **Given** 25,000 lines is chosen, **when** the pane reopens, **then** the new value is applied without reconnecting the shell.
  - **Given** a stored value of 7,777, **when** the pane opens, **then** it uses 5,000 and writes nothing back.
  - **Given** a 390 px phone, **when** the setting is changed, **then** the terminal refits and keeps its visible rows.
- **Verification:** run `cd web && npm run test` for `appearance.test.mjs`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/terminal-scrollback.e2e.mjs`.

### W-010: Read a pane log from reet

- **Gaps:** G-010.
- **Behaviour:** Add a read-only log viewer for a pane that is logging, with a size cap, search and a clear statement that the file stays on the machine. Never copy the whole log into the controller's database. Access follows the session's own access rule.
- **Owned files:** `internal/terminalproto/` (bounded read), `internal/terminalhost/pane_log.go`, `internal/terminalbroker/pane_log.go`, `internal/api/terminal_pane_log.go` (new), `internal/api/terminal_pane_log_test.go` (new), `web/src/lib/desks/LogViewer.svelte` (new), `web/src/lib/desks/DeskPane.svelte`, `web/tests/desk-pane-log.e2e.mjs` (new).
- **Depends on:** W-004, because both edit the terminal protocol and the machine host. Within Stream C it follows W-006.
- **Acceptance criteria:**
  - **Given** a pane that is logging, **when** its log is opened, **then** the last bounded chunk is shown with its size and a note that it is read-only.
  - **Given** a log larger than the cap, **when** it is opened, **then** only the cap is read and the view says so.
  - **Given** a viewer or a session the person cannot read, **when** the log is requested, **then** it is refused and no content is returned.
  - **Given** logging is switched off, **when** the viewer opens, **then** it says there is no log and offers the existing switch.
- **Verification:** run `go test ./internal/terminalproto ./internal/terminalhost ./internal/terminalbroker ./internal/api`; run `cd web && npm run build`; start a preview and run `REET_UI_URL=http://127.0.0.1:4173 node tests/desk-pane-log.e2e.mjs`.

## 6. Independent implementation streams

A stream may start only when every file it owns is free. Shared files belong to one stream only. Cross-stream work is sequenced, never called independent.

| Stream | Work items | Owned application files | Owned test and documentation files | Dependencies |
| --- | --- | --- | --- | --- |
| A. Terminal core | W-001, W-003, W-005, W-008, W-009 | `web/src/lib/terminal/linkify.ts`, `web/src/lib/terminal/search.ts`, `web/src/lib/terminal/shortcuts.ts`, `web/src/lib/terminal/appearance.ts`, `web/src/lib/terminal/keyboard.ts`, `web/src/lib/terminal/TerminalPane.svelte`, `web/src/lib/terminal/TerminalAppearance.svelte` | `web/src/lib/terminal/linkify.test.mjs`, `web/src/lib/terminal/search.test.mjs`, `web/src/lib/terminal/shortcuts.test.mjs`, `web/src/lib/terminal/appearance.test.mjs`, `web/tests/terminal-links.e2e.mjs`, `web/tests/terminal-search.e2e.mjs`, `web/tests/terminal-shortcuts.e2e.mjs`, `web/tests/terminal-appearance.e2e.mjs`, `web/tests/terminal-scrollback.e2e.mjs` | None. W-008 then W-009 are ordered inside the stream because they share `appearance.ts`. |
| B. Workspace navigation | W-002, W-007 | `web/src/lib/terminal/tabs.ts`, `web/src/lib/terminal/palette.ts`, `web/src/lib/terminal/CommandPalette.svelte`, `web/src/lib/terminal/TerminalWorkspace.svelte` | `web/src/lib/terminal/tabs.test.mjs`, `web/src/lib/terminal/palette.test.mjs`, `web/tests/terminal-tabs.e2e.mjs`, `web/tests/terminal-palette.e2e.mjs` | None. |
| C. Session output and logs | W-006, W-010 (sequenced) | `internal/api/terminal_search.go`, `internal/terminalbroker/search.go`, `internal/terminalproto/`, `internal/terminalhost/pane_log.go`, `internal/terminalbroker/pane_log.go`, `internal/api/terminal_pane_log.go`, `web/src/lib/terminal/globalSearch.ts`, `web/src/lib/terminal/TerminalWorkspace.svelte`, `web/src/lib/desks/LogViewer.svelte`, `web/src/lib/desks/DeskPane.svelte` | `internal/api/terminal_search_test.go`, `internal/terminalbroker/search_test.go`, `internal/api/terminal_pane_log_test.go`, `web/src/lib/terminal/globalSearch.test.mjs`, `web/tests/terminal-global-search.e2e.mjs`, `web/tests/desk-pane-log.e2e.mjs` | W-006 is sequenced after Stream B, which owns `TerminalWorkspace.svelte`. W-010 waits for W-004, which edits the same protocol and host files. Stream C cannot start W-010 until Stream D has landed W-004. |
| D. Terminal protocol | W-004 | `internal/terminalproto/`, `internal/terminalhost/`, `internal/terminalagent/agent.go`, `internal/terminalbroker/broker.go`, `web/src/lib/terminal/marks.ts` | `internal/terminalhost/` tests, `internal/terminalagent/` tests, `internal/terminalbroker/` tests, `web/src/lib/terminal/marks.test.mjs`, `web/tests/terminal-marks.e2e.mjs` | W-004 edits `web/src/lib/terminal/TerminalPane.svelte`, which Stream A owns, so it is sequenced after Stream A completes. |
| E. Audit upkeep | none | none | `docs/desk-terminal-ux-audit.md`, `internal/desk/audit_doc_test.go` | None. This stream only keeps the document and its check true. |

Shared-file exclusions in this plan:

- `web/src/lib/terminal/TerminalPane.svelte` belongs to Stream A. Stream D may only edit it after Stream A completes every item that touches it (W-001, W-003, W-005, W-008, W-009).
- `web/src/lib/terminal/TerminalWorkspace.svelte` belongs to Stream B until Stream B completes. Stream C then takes it for W-006; no other stream edits it.
- `web/src/lib/desks/DeskPane.svelte` belongs to Stream C. Stream A must not edit it for appearance or search.
- `internal/terminalproto/` and `internal/terminalhost/pane_log.go` belong to Stream D until W-004 lands; Stream C then takes `pane_log.go` for W-010.
- `web/src/lib/terminal/appearance.ts` and its test belong to Stream A and serve W-008 and W-009, which are ordered.

## 7. Product decisions and out-of-repository constraints

### Q-1: May this audit name the compared products?

- **Decision needed:** choose an exception to the `AGENTS.md` naming rule, keep the comparison outside repository docs, or keep the role labels used here.
- **Affected gaps:** all. The technical findings do not change, but the source links and the precision of the matrix do.
- **Options:** (a) maintainer-approved exception for this internal audit; (b) keep the named comparison in the design record and only role labels here; (c) publish role labels only.
- **Blocker:** `AGENTS.md` forbids naming the compared products in a doc. This document follows option (c) until the maintainer decides. The source list with links and access dates is held outside the repository.

### Q-2: Are native clients or hosted credential sync in scope?

- **Decision needed:** confirm that native mobile and desktop clients, and a hosted vault, remain out of scope.
- **Affected gaps:** none. They are not recorded as gaps.
- **Options:** keep the browser as the only client; add a thin native shell later; add a separately hosted sync service.
- **Blocker:** a native client doubles the surface, and hosted credential sync conflicts with the self-hosted, no-external-service premise.

### Q-3: Is SFTP or port forwarding wanted?

- **Decision needed:** choose whether reet should manage files and tunnels, or leave both to the SSH configuration and tools on the machine.
- **Affected gaps:** none. The inventory records them as `Not found in repo` and the matrix does not convert that into a competitor gap.
- **Options:** document the existing tools; add a file browser over the machine connection; add forwarding rules to a session.
- **Blocker:** both need new machine protocol work and a security review of file paths and listening ports.

### Q-4: What should a link do?

- **Decided, 23 December 2026:** a detected address, after a modifier and a question. OSC 8 stays off.
- **Decision needed:** choose between no links, a client-side detector with confirmation, or trusting OSC 8 from programs.
- **Affected gaps:** G-001 and W-001.
- **Options:** keep links off; activate a detected URL after a modifier and a confirmation; allow OSC 8 after a confirmation.
- **Blocker:** terminal output is untrusted, and OSC 8 lets a program choose the destination text and the target independently.

### Q-5: How long should output be kept?

- **Decided, 23 December 2026:** 10,000 lines on the machine for every new shell, with no setting. The sheet keeps its own cap.
- **Decision needed:** choose the default scrollback and whether the saved-output sheet should follow it.
- **Affected gaps:** G-009 and W-009.
- **Options:** keep 5,000; offer a setting; let the machine keep a larger ring and read it on demand.
- **Blocker:** browser memory and the existing 256 KiB read cap. A larger default must be measured on a 390 px phone.

### Q-6: Should a pane log be readable in reet?

- **Decision needed:** choose between file-only logs and a bounded read-only viewer.
- **Affected gaps:** G-010 and W-010.
- **Options:** leave the file on the machine; add a bounded viewer; add download only.
- **Blocker:** logs can contain secrets and can be large. Any read needs the session's access rule and a hard cap.
