## VM-PREPARE-PROGRESS-1: reet agent vm prepare says how much of the stock image has arrived (28 December 2026)

Why. `prepare` said "Fetching the stock image." and then nothing until all 244 MB had come, which looks the same as being
stuck.

What changed.

- `vmhost.FetchImage` takes a writer that is given what arrives. It is given nothing when the image is there already.
- `internal/scan/agent_vm_download.go`: `vmDownload` counts it. At a terminal it writes over one line, five times a second at
  most. Anywhere else (reet's home, a pipe, the template a machine makes again in the background) it writes a line for each
  tenth, without control characters. `reet agent vm setup` runs `prepare`, so it says the same.
- A failure still ends with its reason, which is the line `vmRebuildError` reports.

Checked.

- `go vet` of the changed packages, and the tests of `internal/scan`, `internal/vmhost`, `internal/cliui` and `cmd/reet`.
- The real image was downloaded with the built binary in a throwaway home folder, twice: at a terminal, to the end, and
  stopped as the build began; and from reet's home, cancelled part way, which left no part of the file.

Not checked, and left.

- The set-up was not run through its download, and no template was built.
- The build itself still says only what the guest reports, a line at a time.
