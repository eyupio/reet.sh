## SETUP-S3-PUT-1: a snapshot made by the setup wizard can be uploaded to S3, by the wizard or by a new command (5 December 2026)

Why. The page told people to run `reet setup fetch --s3` on another machine, but nothing in the wizard or the CLI
uploaded a snapshot that already existed, so fetch found nothing unless someone had uploaded by hand.

What changed.

- `reet setup remote put [--json] [--dir DIR] SNAPSHOT` (`internal/setup/cli.go`) uploads a local snapshot by its id and
  prints `Uploaded <id> to <key>.`. Help and usage list it.
- The profile wizard (`internal/setup/wizard.go`), after a snapshot is taken or chosen and when an S3 destination is set
  up on the machine, asks `Upload this snapshot to your S3 destination, so other machines can fetch it?` (default yes).
  It prints `Uploaded to S3.`, or `S3 upload failed: <error>. The snapshot is saved on this machine; run reet setup
  remote put <id> to try again.` and carries on. With no S3 destination it asks nothing.
- `web/src/lib/SetupProfiles.svelte`: two sentences only. The empty state says the snapshot stays on that machine, that
  the wizard offers the upload and that `reet setup remote put SNAPSHOT` does it later. The fetch step says what to do
  if fetch finds nothing.

Checked.

- `TestSetupRemotePutUploadsAnExistingSnapshot` failed with `unknown setup remote command "put"` before the change. Two
  wizard tests (upload offered and done, upload fails and the wizard carries on) failed before it too. A third (no
  question without S3) passed before and after.
- `go test ./internal/setup`, `go build ./...`, `go vet ./internal/setup`, `cd web && npm run check`.

Not checked.

- Not run against a real S3 service, only the fake one the existing tests use.
- The page text was not looked at in a browser.
