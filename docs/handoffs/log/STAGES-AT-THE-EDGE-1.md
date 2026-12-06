## STAGES-AT-THE-EDGE-1: exports and the admin overview say Active and Archived, and the old stage flags are refused (5 December 2026)

Why. The library keeps two statuses, Active and Archived, but three edges still spoke the old stages. The Markdown
export grouped by In use, To test and Parked, the CSV carried `bookmarked` and `used` columns that are always false, the
admin overview counted stages from those same flags, and `PATCH /api/skill` and `POST /api/skills` quietly accepted the
two flags and turned them into a status. A script that still sent them got a 200 and a different result from the one it
asked for.

What changed.

- `markdown` (`internal/api/export.go`) groups by `stageLabel`: Active, Archived, then In use, To test and Parked only for
  a row with no library status. `csvExport` loses the `bookmarked` and `used` columns; the header is now
  `id,name,stage,source,url,installs,installs_week,liked,notes,tags,environments`.
- `adminStatus` no longer sends `stages`. `AdminOverview.svelte` shows `counts.active` "active" and `counts.archived`
  "archived" in place of in use, to test and parked. The web `Counts` type is `{ all, liked, active, archived }` and
  `Tab` and `Flags` lose `bookmarked` and `used`; no reader needed them.
- `PATCH /api/skill` and `POST /api/skills` answer 400 "bookmarked and used are retired. Send status active or archived."
  when either field is present, before anything is written (`stageFlagsRetired` in `internal/api/library_skills.go`).
- `add` no longer sets To test on a skill added from someone's page on this reet, so adding an Archived skill from such a
  page keeps it Archived, as a GitHub skill does. `patchEvent` lost its stage branch, since a patch can no longer carry a
  flag. The comment in `hosted.go` now says the author's library gets it as Active.
- Mocks in `web/tests` and `scripts/capture-*.mjs` send the new `counts` shape and no `stages`.

Checked.

- `TestFilteredMarkdownAndCSV` (new headings and header, no Parked) and `TestStageFlagsAreRefused` (both flags on both
  routes, a refused add adds nothing, `stages` gone, `"active":1`) failed first and pass.
- Tests that set up with the flags (`TestPatchFlagsAndNotes`, `TestImportKeepsLikes`, the list-editor test, the scan
  test in `sync_test.go`) now send `status` or nothing. `PATCH /api/skill` does not take `status`, so the scan test no
  longer archives with it and asserts the notes survive on an Active skill.
- No MCP tool sends either field (`mcp/src/server.ts`, `internal/api/mcp_server.go`), so no tool schema changed.

Not checked.

- Not built: the `stage` alias on `POST /api/v2/skills/bulk` and the `stage` query filter stay. `store.Patch`, the
  `shelf.used` and `shelf.bookmarked` columns, `skill_import.go` and the JSON backup are untouched.
