## LIBRARY-EXPORT-WITH-FILES-1: a library exports with its files and imports on another reet (5 December 2026)

Why. The JSON backup lists skills without their files, so a skill written in reet or kept from a machine could not be
moved to another reet at all, and a linked one came back only if its link still answered.

What changed.

- `GET /api/v2/skills/export` (`internal/api/library_archive.go`) answers `reet-library.tar.gz`: `backup.json` (the
  JSON export without the event log) and, for each library skill reet holds files of, its current files under
  `skills/<name>/` (mode 0755 for an executable file, 0644 otherwise) with `skills/<name>.reet.json`, beside the
  folder, holding its status, origin, origin reference and the backup row it is, if any. The note is outside the folder
  so a skill's own file of any name, `.reet.json` included, travels as one of its files.
- The archive is streamed as it is built, with no `Content-Length`; its headers go out with its first bytes. A failure
  before then is a plain 500; after it the handler panics with `http.ErrAbortHandler`, so the download breaks off and
  what arrived lacks the gzip trailer, never passing for a whole archive.
- `POST /api/v2/skills/import` takes that archive as an `application/gzip` body with the `X-Reet-Import` header (the
  auth middleware exempts exactly that from the JSON check, as it does the sealed-copy upload) and answers
  `{"restored", "withFiles", "skipped", "refused": [{"name", "reason"}]}`. Both routes are `requireWriter`, as
  `POST /api/restore` is, and act on the caller's account only.
- The archive is untrusted. It is read in memory only, under 256 MiB of body, 512 MiB unpacked and 65,536 entries; a
  skill's file is at most `skillbundle.MaxBytes`. A path from the root or with `..` refuses the whole archive; links,
  folders and devices are passed over; a damaged or cut-short archive is a 400 with a plain sentence. Every entry's
  size counts against the unpacked limit straight after the path check, whether it is kept or passed over, and at
  most 1 MiB may follow the end of the tar in the gzip stream (`libraryArchiveMaxTrailing`); more refuses the archive.
- Each skill lands whole or not at all. Its files are checked first with `store.CheckRestoredSkillFiles` (the checks
  `validatePrivateSkill` runs, file check included, saving nothing); a skill that fails is left out with its backup row.
  The rest go through `RestoreSnapshotFor`, then the normal save (`SetSkillContentFor` for a restored row,
  `SaveLibraryContentFor` with origin kind `restore` otherwise), which checks every file again. A name the library
  already has is skipped. `store.FillSkillOriginFor` records the archive's origin where the item has none, and the
  status is set with no grace. Files are saved before the reply, so they never wait on the copy worker;
  `kickSkillCopies` runs for anything still without files.
- Files are saved only into an item the import made or one with no files yet. The shelf ids that already resolve to
  a live item with files are read before the restore; those rows are not restored at all and are reported in
  `skipped`, so that skill keeps its files, head, status and page. A row that still joins such an item is skipped
  too.
- A folder under `skills/` whose `<name>.reet.json` names a `backup.json` row is that row's only when its name is the
  row's skill name (`store.RestoredSkillName`, compared with `store.SameSkillName`) and no other folder names the same
  row. Otherwise each such folder is refused with a plain reason and the row is not restored.
- The Tools page has **Archive with files (.tar.gz)** beside JSON, **Restore from an archive** with a confirm, and the
  notice says how many came back with their files and why any were left out. README and `docs/backups.md` describe both.

Checked. `internal/api/library_archive_test.go` (files across accounts without a fetch, mode, origin and Archived
status, a name the importing account already has, a skill it already holds with files, a skill holding its own
`.reet.json`, a folder not matching its row or sharing it, a refused file, `..` and absolute paths, links, an oversized
entry, the size, entry and body limits, entries passed over and data after the end counted against them, a cut-short or
foreign file, a streamed export and one that breaks off, viewer, signed-out, form and cross-site refusals), the two
route lists in `machine_auth_test.go` and `operator_tokens_test.go`, `web/src/lib/restoreNotice.test.mjs`,
`web/src/lib/libraryArchiveApi.test.mjs` and the `tools` and `archive` sections of `web/tests/first-skills.e2e.mjs`.
Each new test failed before the change. Tools card looked at in light and dark at 390 px and desktop.

Not checked. Earlier versions, public pages, lists and scheduled exports do not travel. If the save of a restored
backup row's files fails after the checks passed (the account's storage limit), the row stays restored without files
and the copy worker fetches it from its link; the reply names it as left out.
