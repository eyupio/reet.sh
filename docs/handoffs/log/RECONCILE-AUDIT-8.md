## RECONCILE-AUDIT-8: the page says why a copy on a machine could not be read (5 December 2026)

Why. A copy that reet could not read showed only "reet could not read this copy", and a skill the machine failed to send
three times showed only "did not send its files after 3 tries". Neither said what in the copy was the cause (a link, a
file that is not a regular file, a size or count limit), so nobody knew what to change.

What changed.

- `skillbundle.IssueWords(code, path)` (`internal/skillbundle/manifest.go`) words a manifest issue code for a person: a
  link, a file that is not a regular file, the file, byte, entry and depth limits, a missing SKILL.md, and any other
  code as "it could not be read (<code>)". An empty path or "." names the copy itself.
- `copyDigest` gains `why` (`internal/scan/reconcile_copies.go`), set from the first issue of the manifest when a copy
  cannot be read. The detail of an edited entry (`internal/scan/reconcile.go`) reads "reet could not read this copy: it
  holds a link at docs/latest". The manifest reports a link by its own path relative to the copy, so that is what shows.
- A copy that is itself a link out of the managed folders is not scanned at all, so it keeps the plain "reet could not
  read this copy".
- `RequestSkillCaptureFor` (`internal/store/store_skill_content.go`): once the attempts are used up, the copy problem
  adds ": " and the wording of the newest failed request's error (`remoteImportFailure`). For `capture_failed` it adds, in
  brackets, `IssueWords` of the first issue the machine's last content observation of that agent's folder holds for the
  skill, for example "laptop did not send its files after 3 tries: reet couldn't read it (it holds a link)".

Checked.

- `TestIssueWords`, `TestReconcileSaysWhyACopyCouldNotBeRead` and `TestCaptureProblemSaysWhy` failed first (undefined
  function, the old detail, a problem ending at "3 tries") and pass.
- `go test ./internal/skillbundle ./internal/scan ./internal/store -count=1` passes; `go build ./... && go vet ./...`
  clean.
