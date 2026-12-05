## SESSION-SKILLS-2: a session can review, re-add and remove a skill whose guidance changed (5 December 2026)

Why. In a session, a skill added to the draft kept its first revision. Once an administrator or the library changed the
skill, nothing told the person, the old text could not be added again at the new revision (the page still posted the old
one and got a 409), and a draft could not be withdrawn at all. A failed insert into the terminal also left a "drafted"
receipt for text that never reached the message, and a caller with no `fits` showed the wrong sentence.

What changed.

- `SkillBuddy.svelte`: a skill the session holds as `drafted` shows Read guidance and Remove while the session is running.
  Reading it shows the current text; when it has changed, the preview says "This skill changed since you added it. This is
  its current guidance." and Add to message posts the new revision. A Factory stage keeps its own sentence and "Use the
  current version" (plan E's behaviour is unchanged). Removing in a session says "Removed from this session's list. Text
  already in your message stays there."
- When `oninsert` answers false (a Skills insert by text or by name), the choice is posted as `dismissed` so no receipt
  stays, the list is read again, and the page says `noRoom` when the caller gave `fits`, otherwise "Nothing was inserted.
  Check the session, then add the skill again." The old `shortcut:` comment is gone.
- `TerminalPane.svelte`: `insertPrompt` returns false when the connection changed and true after the paste, and the
  Suggested skills dialog passes it as `oninsert`.
- The server needed no change: `inspect` already answers `changed: true` for a stored `drafted` record in a running
  session (plan E's stage-receipts commit). `TestASessionCanAddASkillAgainAfterItsGuidanceChanges` is kept as the
  regression test for the session side.
- `docs/skill-buddy.md` says in one paragraph that a changed skill can be added again and a draft removed.

Checked.

- `TestASessionCanAddASkillAgainAfterItsGuidanceChanges` passed before the page change (E's commit already covers it); it
  also checks an unchanged draft is not reported as changed, and that the new revision is accepted and stops reading as
  changed. `terminal-workspace.e2e.mjs` now fails without the sentence, the revision `2` post and the Remove button.
- `terminal-workspace`, `skill-buddy` and `chat` browser suites against a built UI; `npm run check`; the Suggested skills
  dialog at 390 px and 1360 px, light and dark.

Not checked.

- The failed-insert path (`oninsert` false) has no browser test; a chat insert that fails after the save is hard to force.
