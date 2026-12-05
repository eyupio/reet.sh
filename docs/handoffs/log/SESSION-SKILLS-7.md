## SESSION-SKILLS-7: a skill too long for a message is offered by its name when the session's machine has it (5 December 2026)

Why. A personal skill over 1,500 bytes could not be added to a chat message and one over 12,000 could not be loaded at all.
The picker said only "type / in the message box", which is no help in a chat and wrong where the machine has no copy.

What changed.

- `skillbuddy.Skill` gains `Reference` (the sentence that asks the agent to use the skill by name, `reference`) and `Files`
  (the files in the saved copy, `files`; `buddyLoad` sets it). Both are omitted when empty.
- `referencesFor` sets `Reference` on each personal skill whose name equals, in any case, a row the session's agent loads
  natively. `buddyReferences` builds the session's list once with `sessionSkillsFor` and calls it, in the recommendations and
  in an inspect, for a session only. A built-in or community skill never gets one.
- `POST /api/v2/skill-buddy/choose` takes `reference`. A session `drafted` with it answers the sentence as the text, skips the
  1,500-byte check and does not load the skill's text, so one over 12,000 bytes can be named too. If the machine has no copy
  for this agent it answers 409 "This skill is not on this session's machine for this agent." `drafted` without it keeps
  the 400 for a text too long for the composer.
- The picker: a row that cannot be loaded but has a reference gets "Insert its name". A too long preview says "This skill is
  too long to add as text.", then either "Its name asks the agent to use the copy installed on this machine." with the same
  button, or "It is not installed on this machine for this agent." The "type /" sentence is gone. A skill with files beside
  `SKILL.md` says "Only this text is added. The skill's other files stay on the machine." before the add button. The new
  sentences use their own class: the focus screen hides every `.hint`, which would have hidden them on a phone.

Checked.

- `TestReferencesForNamesOnlyAPersonalSkillWithANativeRow` and `TestATooLongSkillNotOnTheMachineIsRefusedByName` failed to
  build ("undefined: referencesFor") and pass.
- `chat` browser suite: a too long skill with a reference shows Insert its name (44 px tall, no sideways scroll at 390 px),
  the click puts the sentence in the composer and posts `reference: true`; a row with none offers no button; the preview shows
  both sentences. Looked at 390 px and desktop.

Not checked.

- Only the endpoint's refusal is tested against a real session; the accepted path (a machine row the agent loads) is covered
  by `referencesFor` alone.
- A drafted by-name receipt holds no text, so for a skill over 12,000 bytes its row's "Read guidance" cannot open one.

Follow-up. A library skill held only in a folder the agent cannot read, with a different native skill of the same name in
the project, was merged into one row that kept its library item, so "Insert its name" recorded the library revision while
the agent loaded the project's copy. A row promoted to native by an entry with another library item (or none) now drops its
`LibraryItem`. `TestAProjectSkillOfTheSameNameStopsALibrarySkillClaimingTheNativeCopy`.
