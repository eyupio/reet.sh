## STAGE-PROMPT-ROOM-1: a stage's opening prompt carries its skills whole, or the stage says why it did not start (5 December 2026)

Why. A stage's skills were written into the opening prompt and then clipped with everything else when the prompt ran
past 8,000 bytes (`MaxOutcomePromptBytes`), so a worker could be told half a skill with nothing saying so. Ten long
criteria and two full skills (6,000 bytes) made it certain.

What changed.

- `stagePrompt` (`internal/gaffer/outcome_runs.go`) now returns `(string, bool)`. It reserves, in order: the stage's own
  instruction and any part lines, the sent-back and usage-limit sentences, the guidance (every `skillbuddy.Prompt`,
  never clipped), the lead-in, the boundary with the criteria, the images line and the two `…` marks. The handover and
  the project brief share what is left, each clipped to the larger of half the room and what the other leaves. When the
  fixed parts alone do not fit, the sent-back reason is clipped to 400 bytes; if they still do not, it returns false.
- `runOutcomeSession` fails a stage that does not fit: a first stage is `failed` with `Not started: the <label> stage's
  skills, instructions and acceptance criteria do not fit in one opening prompt. Remove a skill from the stage or
  shorten the criteria, then try again.`; a later stage is `unfollowed` with the same words after `The <label> stage was
  not started:`.
- `GuidanceFits(own, criteria, guidance)` and `stageFixedBytes = 2000` (`internal/gaffer/pathways.go`).
  `TestTheStageReserveCoversReetsOwnSentences` measures the largest of reet's own sentences (1,124 bytes at the time) so
  the constant cannot drift under them, and `TestTheStageReserveCoversTheWholePromptWithLongNames` measures the whole
  prompt with no brief: a 400-byte sent-back reason, a usage-limit note, four parts with 80-rune names and four later
  custom stages with 40-rune names (1,989 bytes).
- `buddyApply` refuses a choice that does not fit with `<Name> does not fit on this stage: its skills, its own
  instructions and the pipeline's acceptance criteria share one opening prompt. Remove a skill, or choose a shorter
  one.` as the 409's text. The older combined 409 text stays for every other refusal.
- `addStageSkill` (preferences, crew verify skills) leaves off a skill that does not fit; `pathwayStages` names a pathway
  stage whose prompt and skills cannot share one opening prompt.

Not reserved. 2,000 is the most `GuidanceFits(0, nil, MaxStageGuidanceBytes)` allows, so it is not raised further. It
does not cover the outcome's images line, nor four long-named parts with more than four later stages whose names are
40 runes (eight such names reach about 2,160 bytes). A skill can then be accepted on a stage that does not start; the
stage stops at start with its note, which names the cause.

Left alone. A larger opening prompt (8,000 bytes is `terminalproto.MaxPromptBytes`, a protocol change) and guidance
sent as a second message are not built.
