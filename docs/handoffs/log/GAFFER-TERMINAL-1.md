## GAFFER-TERMINAL-1: Terminal permissions and command confirmation for Gaffer (2026-12-02)

Gaffer can now talk to a plain terminal session and, when the person grants it, run one exact command there. The grant
is per account and terminal session, kept in controller memory only, and fails closed to `read` after a restart.

- **Modes:** `read` reads output and files but denies commands with no card; `propose` reads and asks before a command;
  `update` runs commands unless untrusted terminal/tool text was read in that turn, which still forces a card.
- **Record:** `TerminalPermission{sessionId, mode, revision, updatedAt?}`. The implicit default is `read` at revision 0.
  A mode change increments the revision; a stale `PUT` answers `409 permission_changed`.
- **Routes:** `GET`/`PUT /api/v2/gaffer/terminal/sessions/{sessionID}/permission`. Conversations now admit owned
  unarchived raw terminal sessions as well as structured ones. There is no browser route that runs a command.
- **Approval:** the existing tool-answer route accepts `forSession`. A terminal command approval revalidates the saved
  typed action and the grant revision, claims the pending call once, then runs it. `forSession` raises `propose` to
  `update` and makes other pending approvals stale. A non-terminal call with `forSession` is refused.
- **Tools:** `reet_terminal_output`, `reet_terminal_inspect` and `reet_terminal_run`. The target session comes from the
  conversation, never from model arguments. Raw output and file results go to the model but are not kept in the stored
  tool result; the exact pending command is kept in `terminalAction` and `args`.
- **Machine:** `terminal-command-v1` carries one literal command and one Enter through tmux `send-keys -l --`, so the
  browser's attachment is untouched. An older machine answers unsupported and nothing is sent.
- **UI:** a raw terminal chat shows a `Commands` choice (Off, Ask first, Allow), the exact command on a pending card, and
  an `Allow commands in this session from now on` box beside Approve.

Checked with Go tests for the record, fail-closed restart, stale revisions, read denial, propose approval once,
`forSession`, update execution, untrusted read results, the protocol round trip, the broker gate and the literal
`send-keys` arguments. After installing the web workspace, `npm run check` passed (142 unit test files, svelte-check zero
errors and warnings) and `gaffer-chat.e2e.mjs` passed: it now covers the read/propose/update choice, declining a command,
approving one with `forSession`, and a `409` closed request. The machine-side connector was not exercised against a real
terminal.
