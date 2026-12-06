## SESSION-SKILLS-4: the skills picker says which Active skills have not arrived and what changed since the session started (5 December 2026)

Why. The picker listed what a machine held and said nothing about Active skills still on their way, or why they had not
arrived, and nothing about skills that were installed or removed after the session started, which a running agent may
not see until it is told to reload.

What changed.

- `SessionSkills` gains `SyncState` (`syncState`, the machine's state on the Sync page, set by `sessionSkillsFor`),
  `Changed` (`changed`) and `Reload` (`reload`). Only the session route sets `Changed`, from
  `(*store.Store).SkillsChangedOnMachineSince` (skills the machine reported installed or removed after the session's
  `CreatedAt`, once each, by lower-cased name), and sets `Reload` from `reloadNote` when something changed: OpenCode
  restarts the session, Copilot and Antigravity run `/skills reload`, Pi runs `/reload`, Claude Code, Codex and Cline
  need nothing.
- `pendingLine` and `changedLine` (`web/src/lib/terminal/skills.ts`) write the two sentences. `SkillPicker.svelte`
  shows them as `role="status"` notes above the "were read" line, the first ending in an Open Sync link.

Checked.

- `TestSkillsChangedOnMachineSince...` did not build before the method existed; the new `pendingLine` and
  `changedLine` cases in `skills.test.mjs` failed on the missing functions. `TestReloadNoteIsPerAgent` and the extended
  `TestMachineSkillsNamesActiveSkillsTheAgentCannotLoadThere` (`syncState` is `needs-update`) pass.
- The `chat` browser suite, which opens the picker, still passes.

Not checked.

- The session route's `changed` and `reload` fields have no endpoint test of their own; the store query and `reloadNote`
  are tested directly.

Follow-up. A skill that sync replaced with a newer revision during a session was not reported as changed, because a
machine row's `at` only moves when its state does. Rows now also carry `changed_at`, set when a row is first seen, changes
state or changes digest, and `SkillsChangedOnMachineSince` reads that (falling back to `at` for older rows). `at` keeps
its meaning for New on machines and the Sync page. `TestSkillsChangedOnMachineSinceSeesANewerRevisionInstalledOverTheOld`.
