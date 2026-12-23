## PAGES-1: Lists, Setups, Write a skill and Usage rearranged, page by page (23 December 2026)

**Why:** each of these pages puts something in front of its main job. The
[design](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md) says what changes, and the
[plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md) builds it in 13 tasks. Later tasks add to this
file.

**Built so far:**

- The shared page header and the ⋯ menu (`MoreMenu`), already merged in
  [pull request 1335](https://github.com/eyupio/reet.sh/pull/1335).
- Lists: the person's own lists first, one toolbar row, remembered choices for each account, also in the address
  (`listView.ts`), a ⋯ menu on each list, and adding from an address in a dialog. Settings and People open the list
  with `?open=`. One message at a time, so a success never covers a failure's Try again.
- One list, the server's part: `PUT /api/v2/lists/{id}/order` (409 `list_changed` when the ids are not the list as it
  stands), `DELETE /api/v2/lists/{id}/skills` with several ids (all or none), `ids` on `add-to-shelf`, and `addedAt` on a
  list's skills, which the public answer leaves out.
- One list, the page: `ListView.svelte` holds the list, its header, Settings and People, and sends one change at a
  time: one confirmed while another is on its way waits for it, and sends what its form held when it was asked for.
  `lists/ListSkills.svelte` holds the toolbar, choosing, moving and adding; `lists/ListSkillRow.svelte` is a row. Rows
  are dragged with pointer events, not the browser's own drag, so a finger can do it too; only the handle drags, so
  the page still scrolls. A second move builds on the first and is sent once the first is answered. Many chosen go in
  parts: 100 at a time to the library, 50 at a time off the list, because those ids travel in the address. The sort is
  kept for the account (`reet.list.<id>`) and is in the address; the search and filter are neither. On both pages a
  failure stays until it is dismissed or answered (`duration={0}`); elsewhere it leaves by itself, as before.

**Still to come**, as in the plan: renaming a saved setup, Setups and saving a setup from the browser; drafts without a
username, the editor and publishing; the Usage rules and page with Cline; Skill insights, docs and the last look.

**Found on the way:**

- Chrome closes a dialog on a second Escape whatever `oncancel` says, so `WorkspaceDialog` reopens one that may not close.
- An open ⋯ menu is fixed where it opened, so it closes when a scroll moves its button.

**Checked:** `npm run check`; the browser suites `lists`, `more-menu`, `list-load-error`, `work-order`, `empty-states`,
`phone-dialogs` and `loading-width`, the last two in full. Lists was looked at at 1440 px and 390 px, light and dark.

One list, on its own build: `npm run check`; the suites `lists`, `list-load-error`, `community`, `supporting-nav`,
`phone-dialogs`, `phone-zoom`, `more-menu`, `list-panel`, `empty-states`, `loading-width`, `navigation`, `skills-new` and
`skills-prune` (the last two for the bar Skills shares). It was looked at from 320 px to 1440 px, light and dark, and
each main job was done with the keyboard alone. The server's part ran `go test ./internal/store ./internal/api`.

**Not checked:** the other browser suites on the final build, the whole Go suite, Safari, Firefox or a real phone.
