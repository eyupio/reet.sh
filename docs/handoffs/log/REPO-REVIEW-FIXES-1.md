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

**Checked**

- `npx svelte-check --threshold error`: 0 errors, 0 warnings, on each commit.
- `node --test` on `terminal/chatAttachments.test.mjs`, `terminal/drafts.test.mjs`, `syncPage.test.mjs`,
  `theme.test.mjs`.

**Not done, and why**

- Account and admin pages, the API and store, and the CLI and backups are still being fixed on this branch; this entry
  is updated when they land.
- No browser suite has been run yet.
