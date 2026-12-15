## DESK-GAFFER-INLINE-1: Ask Gaffer answers in the Desk command bar and pastes commands ready for Enter (15 December 2026)

The Desk command bar's Gaffer hand-off opened the Gaffer chat panel and turned the typed line into a draft. A person
asking from the bottom bar expected Gaffer's answer to stay there, with the command clickable and pasted into the
terminal ready to send with Enter.

What changed.

- `web/src/lib/desks/gafferInline.ts` asks this raw terminal session's Gaffer conversation through the existing
  conversation and turn routes, streams or polls its answer, and never opens the chat panel.
- `web/src/lib/desks/CommandBar.svelte` shows the answer above the bar and renders commands as buttons. Clicking one
  pastes it into the live terminal with no Enter, then focuses the terminal so the person checks and sends it.
- `web/src/lib/desks/commandBar.ts` extracts deduplicated commands from fenced shell blocks, inline command code and
  pending `reet_terminal_run` proposed commands, rejecting control characters. A fenced block with shell control
  flow, continuations, heredocs or unbalanced quotes is omitted, and executed or failed tool calls are never offered.
- The old Desk draft hand-off and its clash dialog are no longer reached from the command bar; their unused changelog
  fragment is removed. `docs/desks.md` and `docs/gaffer-ai.md` describe the inline answer.

Checked.

- `web/src/lib/desks/commandBar.test.mjs` and `web/src/lib/gafferChat.test.mjs` pass.
- `npm test` in `web/` passes all 154 test files; `svelte-check` reports 0 errors and 0 warnings; `npm run build` passes.
- `REET_DESKS_ONLY=gaffer-inline node tests/desks.e2e.mjs` against a preview passes the inline answer, command paste
  without Enter, terminal Enter send, per-pane ask and touch-target checks. `REET_DESKS_ONLY=command-bar` also passes.

Not done, not checked.

- Not run against a real Gaffer provider or machine: the browser test uses synthetic conversation and turn answers.
- The full Desks browser suite was not completed in this session; only the command-bar and Gaffer inline parts ran.
