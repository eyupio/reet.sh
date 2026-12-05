## PAGE-KEEPS-EXECUTABLE-1: a published page and its index carry which files are executable (5 December 2026)

Why. A script kept from a machine and published has `executable=1` in its revision, but the page served only file
names and bytes. A skill added from that page, by the CLI or by reet itself, arrived with every script at mode 0644, so
`scripts/run.sh` no longer ran.

What changed.

- `(*Store).PublishedHostedExecutable(username, slug)` (`internal/store/store_hosted_source.go`) reads the paths marked
  executable in the head revision of the library skill the page follows (publisher, `library_aliases` of kind `hosted`,
  `library_items`, `private_skill_revision_files`). No column was added: the page follows that head, and the author's
  bundle already carries modes forward. `PublishedHostedFiles` sets `Executable` from it.
- `hostedIndex` (`internal/api/hosted.go`) adds `"executable": [...]` to the skill's entry when the list is not empty. A
  built-in skill, and a page with no script, have no such field.
- `wellKnown` (`internal/skillfetch/fetch.go`) reads `executable` and marks those files. A name that is not among
  `files` is ignored, and an index without the field reads as before.

Checked.

- `TestPublishedFilesKeepExecutable` (store), `TestFetchWellKnownKeepsExecutable` (skillfetch) and
  `TestHostedIndexNamesTheExecutableFiles` (api, also checks a page with no script has no field) failed first, on the
  modes being false and the field missing, and pass.

Not checked.

- The index of a public list (`listIndexEntries`) still names files only, so a skill added through a list address does
  not carry modes.
- Not tried against a real `npx skills` client, which ignores the field.
