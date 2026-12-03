## REPO-REVIEW-FIXES-1: Pages say what failed instead of guessing, and one-click destructive actions ask first (2026-12-03)

Fixes from a whole-repository review of 3 December 2026 for defects, UX inconsistencies and UX gaps. Existing look kept;
no redesign. Each area was fixed separately and committed on its own.

**What changed (web)**

- Gaffer, Factory and desks: a failed crew read shows the error and **Try again** instead of a blank form that Save
  would write over the saved crew (`GafferCrewSettings.svelte`). A failed profile read no longer hides the crew and
  tools. A sent pipeline note is not kept as a draft. Deleting a desk whose shells were not read says so. Worker access
  shows and saves only the session it read. One failed receipts poll no longer blocks the composer. A goal that cannot
  resume says why. A template delete cannot run twice.
- Home, Sessions and the bell: a request that never reached reet shows the sentence written for it, not the browser's
  "Failed to fetch" (catches test `TerminalError`, not `Error`). Approval mode follows `session.yolo` as it changes.
  Rename reopens after an invalid name. The Factory choice is locked on a retried End. The waiting count is cleared on
  sign-out. Jump says **Looking…** while it reads. A failed Mark seen and a refused group are said where the person is
  looking. An empty Sessions page names the Factory when that is why.
- Terminal and chat: **Close** on the side terminal closes the view only; it used to end the shell and delete its
  history. A refused model change puts the picker back. A long paste is refused, not cut at 2,000 characters. An ended
  chat lists its unsent draft and queue with Copy, and Continue carries them to the new session. Chat calls give up
  after 30 s (`CHAT_CALL_MS`, `terminal/api.ts`). A failed skills read no longer claims a skill is unlisted. A failed
  YOLO setting read says so and reads again. The last `window.confirm` (uncommitted worktree changes) is now
  `ConfirmDialog` in both callers; `confirmDiscardWorktree` became `discardWorktreeBody`.
- Machines, skills, lists and prompts: **Merge** tags asks first and says it applies to everyone. Enter in the prompt
  picker inserts the focused prompt. Import errors stay until the next action; poll errors clear on a good read. List
  notes and open settings survive other actions, and Undo is a toast. A failed read is no longer an empty page
  (Setups, tags, skill activity). The Sync page says how old its data is when a refresh fails.

- Account and admin: Disable, Reset password and Revoke tokens ask first. A new token or temporary password can be
  dismissed. Hosting warns before leaving with unsaved changes and keeps the slug it read. Backups keep what the person
  typed after an action and move focus to the restore notice. A refused change puts its control back (users, tickets,
  spaces, MCP access, device push). Space notification settings are read in parallel, each with its own error. Test
  email is off while the form differs from what is saved. An emptied prune field saves as 0. A copy that failed says
  **Not copied**. A sign-in that ended mid-page goes to sign-in (`signInEnded` in `api.ts`).
- A type floor slip in three new styles was caught by `typeScale.test.mjs` and raised to 14 px.

**What changed (server, CLI)**

- Backups: a restore is refused while an import is staged, and a swap never overwrites an earlier set-aside copy.
  `ShipMissing` sends newest first, no more than each destination keeps, each upload under a timeout. `reet backup run`
  exits with an error when an item reached no destination. `--password`/`--passphrase` print a deprecation line.
- CLI: the env file also reads `SKILLS_SH_TOKEN` and `OLLAMA_API_KEY`; `branches --yes --json` prints `{}` when nothing
  is pruned; usage lists agent, configure and help. A terminal command with a control character (other than tab) is
  refused, and the Gaffer checks it the same way.
- Lists and teams: a skill names only the lists the person could open (the rule of `ListAccessFor`). A disabled account
  can be taken out of a team. A list cannot be handed to a disabled account. Changing the role of, or removing,
  someone not on a list is 404 (`SetListMemberRole` never adds a person; it used to).
- Tags: `POST /api/skill/tags` checks the skill is in the caller's library first (404, was a 500), and the bulk call
  tags only the caller's own skills and reports that count as `tagged`. Removing still applies to every id.
- `join` keeps the sign-up limits (name 100, password 1,024).
- A restore that creates a shared catalogue row writes its identity only, with the slug as name, as `EnsureSkill` does;
  the snapshot's name, description and counts no longer reach other accounts. `TestRestoreLeavesTheSharedSkillRowAlone`
  was changed to say so.

- Dependencies: `mcp/package-lock.json` moves `cross-spawn` (via `@modelcontextprotocol/client`) from 7.0.6 to 7.1.2
  for GHSA-ghv9-86vm-4v8m, command injection on Windows when spawning batch files. Lockfile only; `npm audit` is clean
  in `mcp/` and `web/`.

**Checked**

- `npx svelte-check --threshold error`: 0 errors, 0 warnings, on each commit. `npm run check` passes.
- `go build ./...`, `go vet`; `go test -count=1` on `internal/api` (329 s), `internal/store`, `internal/backup`,
  `internal/gaffer`, `internal/terminalproto`, `internal/terminalhost` and `cmd/...`: all pass. Each server fix has a
  test; the list-name test was seen to fail before its fix.
- Browser suites against a built UI, all passing (42): chat, chat-controls, chat-recovery, chat-codex, chat-claude,
  terminal-focus, terminal-lifecycle, session-workspace, launch, start-agent, phone-drafts, gaffer-settings,
  gaffer-factory, gaffer-goal, gaffer-chat, factory-templates, desks, work-order, sessions, home, projects, navigation,
  community, lists, machines-fleet, add-machine, machine-import, sync-page, setups, fleet-setup, fleet-software,
  first-skills, phone-dialogs, admin-users, admin-backups, admin-email, admin-operator-tokens, account-tokens,
  account-sessions, spaces, public-workspace, first-run. `home` failed once only because the UI was rebuilt while it
  ran; it passed alone on the finished build.
- `public-workspace` failed in CI: the hidden username field on Join took the page's `input { width: 100% }` and
  widened the page at 320 px. The rule is now `input:not(.vh)`, as on the sign-in page.
- `chat.e2e.mjs` failed in CI after the model fix: it never answered `POST chat/model`, so the old code's kept-refused
  model had hidden the gap. The test now answers it.

- The automated review's one finding was taken: a chat send that gets no answer now says it may not have been sent,
  so the person checks before sending again (`ChatPane.svelte`).
- `desks` failed once in CI at the terminal actions menu, in code this branch did not touch; the cause was not found and
  it is in `flaky-tests.md`.

**Not done, and why**

- `-race` was not run locally; CI runs it. `mcp/` tests pass locally (18 of 18).
- Not seen to fail before its fix: the restore identity test.
- Client-visible status changes (list member 404, transfer 400, tag 404, lower `tagged` count, join 400): the web client
  shows the server's sentence, so nothing in `web/src` changed for them.
