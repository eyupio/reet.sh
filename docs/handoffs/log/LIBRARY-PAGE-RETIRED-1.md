## LIBRARY-PAGE-RETIRED-1: the Library page is retired and its address opens Skills (5 December 2026)

Why. The Library page listed the same skills as the Skills page, with a status control that wrote only the item and did
not start the copy worker or leave an Activity entry, so a change made there reached no machine. Skills already does
all of it, so the owner decided to retire the page.

What changed.

- `/library` opens the Skills page and the address bar is replaced with `/skills` (query and hash kept). The More menu
  has no Library entry. The address still serves the app (`internal/webroute/routes.go`), so old bookmarks work.
- Removed `Library.svelte`, `libraryView.ts` and its test, the `getLibrary`, `setLibraryStatus` and `LibraryItem` client
  code, the `library` and `library-machine-flow` browser suites (and their lines in `web/tests/ci-terminal-ui.txt`),
  and the mocks of `/api/v2/library` that only that page read.
- Removed `PATCH /api/v2/library/{item}`, `SetLibraryStatusFor` and `ErrLibraryConflict`. Three Go tests that used it
  call `SetSkillStatusFor`; the stale-version refusal test went with the version check it covered.
  `GET /api/v2/library` and `GET /api/v2/library/{item}` stay.
- `navigation` and `supporting-nav` no longer expect a Library entry or page.

Checked.

- The new `library address` section of `skills-new.e2e.mjs` failed before the change (no Skills tabs at `/library`) and
  passes after.

Not checked.

- The two remaining `GET` library routes and the other leftovers are left for the route clean-up.
