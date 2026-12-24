## PAGES-4: Write a skill opens on the writing, and a draft stays off the machines (23 December 2026)

**Why:** Write a skill asked for a permanent username before anything could be written, a first save put a half-written
skill on every machine, and the list and the editor shared one narrow page. It carries on from [PAGES-2](PAGES-2.md):
tasks 8, 9 and 10 of the [plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md), from the same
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
- A rename that names no version keeps the skill's version, so a page from before versions can save its words after it. The
  library entry and the removal list still get the time of the rename.

**What changed on the page:**

- `Hosting.svelte` loads, reads which view the address asks for and holds the dialogs. The rest is in `lib/writing/`:
  `WrittenSkills` (the list), `NewSkill` (the start dialog), `SkillEditor`, `SkillFiles` (its Files tab), `PublishSkill`
  (the Publish dialog), `OnMachines` (the switch), `ImportSkills`, `written.ts` and `files.ts`. The rules of a draft and the save bar are in `skillDraft.ts`.
- `?edit=`, `?new`, `?import` and `?item=` open what they did. Going between the list and an editor loads no page, so Back
  and Forward work, and unsaved writing is asked about whichever way it is left.
- The editor's one truth is the SKILL.md text. The fields read it with `readDraft` and change single lines with
  `writeDraft`. A header they can't show opens the plain file and says why, and no save rewrites it.
- `PageHeader` takes a `badge`, drawn in the title: Draft or Published.

**Worth knowing:**

- The switch is one change a press. It waits for a save on its way, saves a draft's unsaved text before it goes on, and
  then shows what the server answered. On a published skill it only changes the status: unsaved text is never published by
  it, and the machines get the last saved version. Pressed off during a save, it comes off whether or not that save goes
  through. Pressed off on a new skill that an earlier save had put there with its answer lost, it comes off with the next
  save, and words changed since are saved only after that. A switch nobody pressed moves nothing, as the skill may have been
  switched on in another tab.
- The switch is for machines using Existing sync, and no machine added today can use it. The Skills page's `machines` counts
  the machines that install skills by themselves now: on Existing sync, not paused, and on this skills protocol. When it is 0
  and no machine is paused or waiting for an update (of its own or of reet), the switch, Import and the Publish dialog say
  that no machine installs skills by itself yet and link to `/skills#core-skills`. When one is, or the page was not read, they
  give no such advice (`followers`): following it would mean leaving Existing sync, which can't be chosen again. Setting a
  machine to Follow Core installs nothing either: each addition is confirmed on that machine, and the line says so.
- `onMachines` does not count `untouched` for a written skill: that copy is the machine's own, and a delete leaves it there.
- The page's changes go one at a time (`inTurn` in `written.ts`), so none is made with what an earlier one was about to
  change. A skill changed, renamed or switched on somewhere else keeps the words here and offers **Save over it**, and the
  bar says where the words go: the public page, the machines, another name. The draft takes over a name given there, unless
  one was typed here. One deleted somewhere else is written again as a draft, off the machines, and the bar says so.
- A change whose answer was lost is looked up at once. When reet can't be read either, the versions it may have made count
  as this page's own (`isOurs` and `perhaps` in `written.ts`), so none reads as "somewhere else". When one of them put the
  skill on the public page, or on the machines and the switch was not turned off since, the next save stops once and says so.
- What is typed during a save stays and counts as unsaved, but for one case in Known limits. A save that answers after the
  person has opened another skill updates the list only.
- Where a skill stands comes from the two reads of the Skills page. When they fail or are slow the list and the editor work
  without that line. They are read again every 15 seconds while something is moving.
- The editor sets `--gaffer-reserve` to 0: the launcher already rests above the save bar, so room kept under it was empty.
- `PublishSkill` says the address, what others get, and asks for the username only when there is none. The editor opens
  it, and so does the Skills page when `/publish` answers `username-needed`. With a username the Skills page keeps its own
  short confirm, which changes nothing about the machines.
- Its switch is the person's answer to who gets the words. It starts on for a first publish and as the skill is now for one
  that was public before: `publishesOn` tells by the row's `shelfId`, which is `hosted/…` for good after a first publish. When
  the row was not read nobody knows which it is, and it starts as the skill is now. A skill that came from somewhere else
  can't be told either, and starts on. An answer given in the editor's dialog is kept until
  the page finds the skill public, or its own switch is used.
- In the editor, off takes an active skill off the machines **before** the publish, as the words are new, and on puts it there
  **after**. The Skills page publishes first and sets the status once, after it: the machines follow those same files
  already, and a refused publish moves nothing. Both use the status route: `/publish` and a save never change the status of a
  skill that exists. What went through before a refusal is said with it, on the bar or the page.
- A username whose answer was lost, or that is refused because one is set, is read again before anything is said: it may have
  been taken by that very press. One that is another person's has the code `username-taken`, and nothing needs reading.
- The dialog stays open only when a username was claimed and the publish then failed. Every other failure closes it, so that
  the page's sentence is read before Publish… can be pressed again. Left after a publish nobody knows the end of, the Skills
  page says so and reads both tabs.
- What the dialog shows is what is published. A prefix changed in another tab waits until it is closed, and a publish pressed
  in between is stopped, with the new name said.
- A change whose answer was lost and could not be looked up is never told as a fact: `Unsure` and `outcome` in `written.ts`
  make the sentence, and the header leaves out Draft or Published until that is known.
- The save bar moves up with the end of the page, and the toast rests above it wherever it is (`clearance` is measured from
  the bar). It lay over the bar's buttons when the page was scrolled to its end.

**Known limits:**

- A script that sends no `updatedAt`, and a new skill from a page opened before this change, can still replace newer text.
- A file with both kinds of line end gets one kind once its text is changed here.
- Publish on the Skills page with a username does not look a lost answer up. Reading the page again shows what it is.
- A skill renamed in another tab while the Skills page is open is published under its new name, which the page then says. Its
  row has the old name until it is read again.
- A save that waits until a new skill is off the machines saves the words as they are by then, so what is typed meanwhile
  goes with it.
- A paused machine counts whatever its mode, so a paused one on Scan only also hides the way to Core skills. The line stays
  after a skill was added there, as the page does not read Core.
- A new skill whose first save was lost, with reet out of reach, and that is given another name before the next save, is two
  skills. The first keeps its name, its text and its place on or off the machines, whatever the switch says by then.

**Checked:** `npm run check`; on the last build the browser suites `write-skill` (new), `first-skills`,
`written-skill-record`, `skill-open`, `empty-states`, `supporting-nav`, `navigation`, `phone-dialogs`, `phone-zoom`,
`skills-prune` and `loading-width`; `go vet ./...`, all of `internal/store`, and the skills, hosting and sync tests of
`internal/api`. It was looked at 390 px and 1440 px wide, light and dark; the suite measures sideways scroll, text size and
touch targets at 320 px and 390 px. One skill was taken from draft to delete against the real server with a new database:
saved without a username, a file name refused, switched on and off, renamed, published, unpublished, deleted.

For the Publish dialog, on its last build: `npm run check`, every unit test of the client, and the suites above with
`account-profile`, `core-skills`, `skills-new` and `lists`. A real server with a new database and two accounts
without a username: a first publish with the keyboard alone, a reserved and a taken name, published off the machines, a skill
switched on in another tab and one deleted while the dialog was open, and a publish from the Skills page. After its review:
the skills, publishing, `phone-dialogs`, `setups` and `usage` suites again, the hosting tests of `internal/api`, and a real
server with two tabs for a prefix changed under the dialog, a lost publish that was then left, and a machines read that failed.
After its second review: `write-skill`, `skill-open`, `first-skills` and `written-skill-record`, every unit test of the client,
and the skills, hosting and sync tests of `internal/api`. After its third: the unit tests, `write-skill` and `skill-open`.

The whole change was then read once more and used on a real server with a real agent on Existing sync, with a database written
by main, and with main's page left open over the upgrade. On the finished work: `npm run check`,
`go vet ./...`, all of `internal/store`, `internal/skillbundle` and `internal/api`, and 25 browser suites, the ones named here
among them. `lists` failed once and showed a race in the test itself (the library was changed before the question's read was
answered), which is fixed. After the last change: `npm run check` and the eight suites that read these pages.

**Not checked:** the whole Go suite with `-race` (left to CI), older command-line versions against the new server, a screen
reader, Safari, Firefox or a real phone.
