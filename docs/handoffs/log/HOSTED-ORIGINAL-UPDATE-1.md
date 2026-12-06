## HOSTED-ORIGINAL-UPDATE-1: a skill added from a page on this reet can be updated, and built-in pages can be added (5 December 2026)

Why. A skill added from a page another person published on the same reet was copied once and then refused "Update from
original" with "This skill has no original link to update from.", so it never followed the author. Adding a built-in
skill (`/eyupio/reet-api-design`) by its page link failed with "published skill not found", because built-ins are
shipped in the binary and hold no published row.

What changed.

- `hostedPageFiles` (`internal/api/skill_copies.go`) is the files of a page on this server: the built-in skill's when the
  binary ships one, else `PublishedHostedFiles`. `copyHostedSkill` uses it.
- `fetchOriginal` reads a hosted source from `hostedPageFiles` (nothing is downloaded, no download slot is taken) and
  carries on as for any other source, including copying without the files reet will not hold. A skill with no source
  and an item that is not a skill still have no original.
- Follow-up: the hosted branch of `fetchOriginal` drops the refused files too when the skill was copied without them
  (`acceptedFiles`, shared with `copyHostedSkill`), so its update compares equal and can be applied. The test writes the
  refused file into the page's row, as publishing here refuses it.
- Follow-up: when the author has unpublished or deleted the page (or was disabled), the original route answers 502 "The
  page is no longer published." instead of "Couldn't get the original."; the skill's files stay as they were.
- `parseSkillInput` accepts a link to a built-in page before asking the store.

Checked.

- `TestASkillFromAPageHereFollowsTheAuthorsUpdate` and `TestABuiltInSkillCanBeAddedFromItsPage` failed with the 404 and
  "published skill not found" above, and pass. `TestForeignHostedSkillGetsTheFilesOfItsPublishedPage` now expects the
  original to be readable. Every built-in skill's files pass the per-file save check.

Not checked.

- The Skills page was not driven in a browser; the "Update from original" button already shows for imported skills.
