## SESSION-SKILLS-9: a skill inserted from a session's Skills list is recorded, and a project's used skills lead its next session (5 December 2026)

Why. A skill added to a session through the Skills picker left no trace: the session showed nothing as used, and the
next session in the same project suggested skills from the task text alone, however often the team had reached for the
same one.

What changed.

- `POST /api/v2/terminal/sessions/{id}/skills/used` (`terminalSkillUsed`, `internal/api/terminal_skills.go`) takes
  `{"skillId": "<row id>"}` of the session's own list. A row with a library item records a `drafted` receipt
  `library:<item id>` in the session's scope (revision of the item, reason "Inserted from Skills.") and answers 204. A
  row with no library item answers 204 and records nothing. A row not in the list answers 404. It is registered with
  `s.terminal`, as the install route beside it, so it needs an account cookie, the allowed origin and the session's owner.
- `SessionSkill.LibraryItem` (JSON `libraryItem`, omitted when empty) carries the library item of a library skill's row.
- `(*store.Store).SkillBuddyProjectSkillsFor` lists skill ids with a `drafted`, `selected` or `prepared` receipt in other
  sessions of a project, newest first, ten at most. `buddyRecommendations` puts up to two of them that the catalogue still
  holds, and that are not already shown, first with the reason "Used in this project before."; the list stays at four.
- The terminal and chat pick handlers call `skillUsed` (`web/src/lib/terminal/api.ts`) after a successful insert and ignore
  its failure. The terminal only does so when the paste did not refuse.

Checked.

- `TestSkillBuddyProjectSkillsForListsWhatOtherSessionsOfTheProjectUsed` did not build before the method existed, and now
  covers the other project, suggested and dismissed receipts, the asking session, the limit of ten and another account.
- `TestUsingAPickerSkillLeavesAReceipt` did not build before `LibraryItem` existed; it also checks a repeat keeps one
  receipt, an unknown row (404), no cookie (401), a foreign origin (403) and another account's session (403).
- `TestSkillsUsedInAProjectLeadItsNextSession`: the used skill is first in the project's next session and absent from a
  session outside the project. `skillUsed` has a unit test in `web/src/lib/terminal/skills.test.mjs`.
- The `terminal-workspace` and `chat` browser suites pass against a built UI.

Not checked.

- A skill inserted in the start dialog (no session yet) and MCP loads are not recorded: no session or connection is tied to
  them. A skill with no library item (a project's own or New on the machine) is not recorded.
