## PAGES-1: Lists, Setups, Write a skill and Usage rearranged, page by page (23 December 2026)

**Why:** each of these pages puts something in front of its main job. The
[design](../../superpowers/specs/2026-12-23-lists-setups-skills-usage-design.md) says what changes, and the
[plan](../../superpowers/plans/2026-12-23-lists-setups-skills-usage.md) builds it in 13 tasks. Later tasks add to this
file.

**Built so far:**

- The shared page header and the ⋯ menu (`MoreMenu`), already merged in
  [pull request 1335](https://github.com/eyupio/reet.sh/pull/1335).
- Lists: the person's own lists first, one toolbar row, remembered choices for each account (`listPrefs.ts`), a ⋯ menu on
  each list, and adding from an address in a dialog. Settings and People open the list with `?open=`. One message at a
  time, so a success never covers a failure's Try again.

**Still to come**, as in the plan: list order, bulk remove and adding some (server); the single-list page; renaming a
saved setup, Setups and saving a setup from the browser; drafts without a username, the editor and publishing; the Usage
rules and page with Cline; Skill insights, docs and the last look.

**Found on the way:**

- Chrome closes a dialog on a second Escape whatever `oncancel` says, so `WorkspaceDialog` reopens one that may not close.
- An open ⋯ menu is fixed where it opened, so it closes when a scroll moves its button.

**Checked:** `npm run check`; the browser suites `lists`, `more-menu`, `list-load-error`, `work-order`, `empty-states`,
`phone-dialogs` and `loading-width`, the last two in full. Lists was looked at at 1440 px and 390 px, light and dark.

**Not checked:** the other browser suites on the final build, Safari, Firefox or a real phone. No Go code changed, so the
Go suite was not run.
