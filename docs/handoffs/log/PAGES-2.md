## PAGES-2: One list opens on its skills, and can be put in order (23 December 2026)

**Why:** the page of one list showed each skill as a tall card built round a raw install command, and its skills could not
be searched, sorted or put in order. It carries on from [PAGES-1](PAGES-1.md): tasks 3 and 4 of the
[plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md), from the same
[design](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md).

**What changed:**

- The server's part: `PUT /api/v2/lists/{id}/order` (409 `list_changed` when the ids are not the list as it stands),
  `DELETE /api/v2/lists/{id}/skills` with several ids (all or none), `ids` on `add-to-shelf`, and `addedAt` on a list's
  skills, which the public answer leaves out.
- `ListView.svelte` holds the list, its header, Settings and People, and sends one change at a time: one confirmed while
  another is on its way waits for it, and sends what its form held when it was asked for.
- `lists/ListSkills.svelte` holds the toolbar, choosing, moving and adding; `lists/ListSkillRow.svelte` is a row. Rows are
  dragged with pointer events, not the browser's own drag, so a finger can do it too; only the handle drags, so the page
  still scrolls. A second move builds on the first and is sent once the first is answered.
- Many chosen go in parts: 100 at a time to the library, 50 at a time off the list, because those ids travel in the
  address.
- The sort is kept for the account (`reet.list.<id>`) and is in the address; the search and the filter are neither. The
  Lists page keeps its choices the same way now, and `listView.ts` took the place of `listPrefs.ts`.

**Worth knowing:**

- One message at a time. What was already on its way joins a refusal, or a removal that can be undone, instead of covering
  it, and its Undo then names the skill. On Lists and on one list a failure stays until it is dismissed or answered (`duration={0}`); elsewhere it leaves by
  itself, as before.
- Settings follows the list field by field, and person by person, in all but what was changed in it. A group and its role
  are one field, so a role never moves to another group. What was changed is kept through a reload, a refusal and a visit
  to People, until it is saved or Cancel is pressed (`mergeSettings` in `lists.ts`), as far as the list as it is now allows
  it: a list made public elsewhere excludes nobody. When that leaves nothing to send, the page says so instead of "saved".
- A save sends only what differs from the list as last read (`settingsChanges`), because an audience that is sent replaces
  the list's people: sending all of it gave access back to someone just taken off in People. A new visibility alone goes
  without the audience, and the server fits the one it has (`TestANewVisibilityAloneKeepsWhoIsOnTheListAsFarAsItAllows`).
- An audience goes whole, so a save that sends one reads the list again first and puts it together from that. One that
  can't be read is not saved. **Known limit:** what somebody else changes in the moment between those two requests is still
  undone. The API takes no single change to a person together with the rest.
- What counts as already in the library is the server's rule, in `heldBy` (`lists.ts`): the same skill, or one whose name
  is the list skill's slug, whatever its source or case. One only seen on a machine is added all the same. So the page
  reads the library with `library=1`, which includes skills written here and never published.

**Found on the way, and left:**

- A skill deleted from the library keeps its shelf row until the purge, and `AddRefsToShelf` counts that row as already
  there. Until then a list offers the skill, adds nothing and says it was already in the library. That needs a change in
  the store.

**Still to come**, as in the plan: renaming a saved setup, Setups and saving a setup from the browser; drafts without a
username, the editor and publishing; the Usage rules and page with Cline; Skill insights, docs and the last look.

**Checked:** `npm run check`, and on the last build the browser suites `lists` and `list-load-error`. On earlier builds of
this page also `phone-dialogs`, `more-menu`, `community`, `list-panel`, `supporting-nav`, `phone-zoom`, `empty-states`,
`loading-width`, `navigation`, `skills-new` and `skills-prune` (the last two for the bar Skills shares).
It was looked at from 320 px to 1440 px, light and dark, and each main job was done with the keyboard alone. The server's
part ran `go test ./internal/store ./internal/api`.

**Not checked:** the other browser suites on the last build, the whole Go suite, Safari, Firefox or a real phone.
