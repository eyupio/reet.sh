## PAGES-4: Write a skill opens on the writing, and a draft stays off the machines (23 December 2026)

**Why:** Write a skill asked for a permanent username before anything could be written, a first save put a half-written
skill on every machine, and the list and the editor shared one narrow page. It carries on from [PAGES-2](PAGES-2.md):
tasks 8 and 9 of the [plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md), from the same
[design](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md).

**What changed on the server:**

- A draft is saved and renamed without a username. Publishing without one is refused with the code `username-needed` (400
  from a save, 409 from `/publish`). A written skill's answers carry `status` and `itemId`, for its owner only.
- `status` in a save is what a **new** skill starts with. Left out it is `active`, as before, so older clients keep what
  they had; the page always sends it. On a skill that exists it changes nothing: that is the status route's job.
- A draft that was never on asks nothing of machines (`writtenNeverOn`). The agent removes any managed folder whose name is
  on the removal list, even one reet never put there, so deleting or renaming such a draft would have removed a person's
  own skill of that name. Keep and Archive refuse a machine's skill while a draft has its name.
- For 10 seconds after a skill is switched off machines are still sent it. A save in that time ends the wait, so
  half-written text is never sent (`settleArchivedTx`).
- A machine's files never take the place of a written skill's text. A written skill reet had no copy of could be captured
  from a machine with a skill of its name, and that replaced the text in Write a skill. It is out of the copy plan now, and
  every way that writes the text from a revision is refused while the newer text has no copy (`ErrWrittenTextNewer`). The
  refusal says that Write a skill holds the newer text and that it has to be saved there first.
- A written skill whose copy could not be made says why (`SkillHealth.reason`), on the Skills page and in the editor, with a
  retry where one can help (`noRetry` when only a new name can). Before, an Active one said "Getting the files" for ever.
- A save says which version it is based on (`updatedAt`) or that the skill is `new`, and is refused in its own transaction
  when reet holds another version or no such skill any more (409 `hosted_skill_changed`), or has that name (409
  `hosted_name_taken`). Beside `updatedAt`, `status` is what the page shows: a save that shows the skill off the machines is
  refused when it is on them. A deleted skill waiting for the purge can't be renamed. `updatedAt` moves only with
  the text, the files or `published`, so the same text sent again is the save already made. Said by neither: as before.
- A save refuses a supporting file whose name the copy would refuse, by the copy's own check (`skillbundle.FromContents`).
- Adding a skill from a list brings back one that was deleted, instead of counting it as there until the purge.

**What changed on the page:**

- `Hosting.svelte` loads, reads which view the address asks for and holds the dialogs. The rest is in `lib/writing/`:
  `WrittenSkills` (the list), `NewSkill` (the start dialog), `SkillEditor`, `OnMachines` (the switch), `ImportSkills`,
  `written.ts` and `files.ts`. The rules of a draft and the save bar are in `skillDraft.ts`.
- `?edit=`, `?new`, `?import` and `?item=` open what they did. Going between the list and an editor loads no page, so Back
  and Forward work, and unsaved writing is asked about whichever way it is left.
- The editor's one truth is the SKILL.md text. The fields read it with `readDraft` and change single lines with
  `writeDraft`. A header they can't show opens the plain file and says why, and no save rewrites it.
- `PageHeader` takes a `badge`, drawn in the title: Draft or Published.

**Worth knowing:**

- The switch is one change a press. It waits for a save on its way, saves a draft's unsaved text before it goes on, and
  then shows what the server answered. On a published skill it only changes the status: unsaved text is never published by
  it, and the machines get the last saved version.
- The page's changes go one at a time (`inTurn` in `written.ts`), so none is made with what an earlier one was about to
  change. A skill changed, renamed or switched on somewhere else keeps the words here and offers **Save over it**, and the
  bar says where the words go: the public page, the machines, another name. The draft takes over a name given there, unless
  one was typed here. One deleted somewhere else is written again as a draft, off the machines, and the bar says so.
- A change whose answer was lost is looked up at once. When reet can't be read either, the versions it may have made count
  as this page's own (`isOurs` and `perhaps` in `written.ts`), so none reads as "somewhere else". When one of them put the
  skill on the public page or the machines, the next save stops once and says so.
- What is typed during a save stays and counts as unsaved. A save that answers after the person has opened another skill
  updates the list only.
- Where a skill stands comes from the two reads of the Skills page. When they fail or are slow the list and the editor work
  without that line. They are read again every 15 seconds while something is moving.
- The editor sets `--gaffer-reserve` to 0: the launcher already rests above the save bar, so room kept under it was empty.
- Publish… asks for a username, if there is none, and then once more in a plain dialog. The Publish dialog of task 10
  replaces both; `onpublish` is where it goes in.

**Known limits:**

- A script that sends no `updatedAt`, and a new skill from a page opened before this change, can still replace newer text.
- A file with both kinds of line end gets one kind once its text is changed here.

**Still to come**, as in the plan: the Publish dialog, saving a setup from the browser, the Usage rules and page with
Cline, Skill insights, docs and the last look.

**Checked:** `npm run check`; on the last build the browser suites `write-skill` (new), `first-skills`,
`written-skill-record`, `skill-open`, `empty-states`, `supporting-nav`, `navigation`, `phone-dialogs`, `phone-zoom`,
`skills-prune` and `loading-width`; `go vet ./...`, all of `internal/store`, and the skills, hosting and sync tests of
`internal/api`. It was looked at 390 px and 1440 px wide, light and dark; the suite measures sideways scroll, text size and
touch targets at 320 px and 390 px. One skill was taken from draft to delete against the real server with a new database:
saved without a username, a file name refused, switched on and off, renamed, published, unpublished, deleted.

**Not checked:** the other browser suites, the rest of `internal/api`, the whole Go suite with `-race`, a real
machine getting a written skill, a screen reader, Safari, Firefox or a real phone.
