## SESSION-SKILLS-12: Factory stage picks keep their old rules, and three session skill details are tightened (5 December 2026)

Why. The whole-branch review found that `Resolve` now guesses a stage from the task's words, and the Factory calls it with
an empty stage for every custom stage and a task that carries the pipeline prompt, so a stage pin or tag could newly apply
to a custom stage. The plan said the Factory does not change. It also found three small untruths in the session skill
picker and its docs.

What changed.

- `skillbuddy.MatchContext.NoStageFromTask` turns the stage guess off. The Factory's call (`internal/api/skill_buddy_factory.go`)
  sets it; chats and MCP keep the guess. Only the stage guess is gated: the wider `phraseFields` words (scenario, design and
  test pins that could never match before) still apply, so they now also reach Factory stages. That is the intended fix.
- `referencesFor` matches a personal skill to a native row by the row's library item (`library:<item>`), not by name. A row
  for the project's own same-named skill has no library item, so the sentence no longer asks for the repo's skill while the
  receipt names the library one.
- `pendingLine` adds a reason only for the sync states that have one. Ruling: the old "installed, but not in a folder the
  agent reads" fallback is dropped for `ok`, `removing` and no state, because the client cannot tell a skill installed in
  another folder from one reet holds no copy of; the lead sentence alone is true in both.
- `docs/terminal-workspace.md` says exactly when a note appears (OpenCode chat, Antigravity with an unknown or old version).
- A lower-case sentence start in a comment in `web/src/lib/install.ts`.

Checked. New `TestACallThatTurnsOffTheStageGuessKeepsStagePinsOut` failed before the flag; `TestAStagePinAppliesInAChatThatNamesTheStage`
unchanged. `skillbuddy` and `api` packages, `npm run check` and `skills.test.mjs` pass.
