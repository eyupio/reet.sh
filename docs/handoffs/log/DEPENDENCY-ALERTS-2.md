## DEPENDENCY-ALERTS-2: Update golang.org/x/net past its known vulnerabilities (28 December 2026)

**Why.** `golang.org/x/net` 0.61.0 spent too long on a long, invalid host name (GO-2026-7051), and reet reaches that code when a
microVM's network rules read a host (`internal/vmegress/rules.go`). DEPENDENCY-ALERTS-1 left it alone; the owner then asked for it.

**What changed.** `golang.org/x/net` to 0.64.0, with the newer `x/crypto`, `x/sync`, `x/sys`, `x/term` and `x/text` it requires. No
code changed. The update also clears the advisories on `x/net` and `x/crypto` in code reet does not call.

**Checked.** `govulncheck` says the code is affected by none. `go build ./...`, a macOS build, and the tests of the packages that use
these modules pass, apart from `internal/store`, which was left to CI.

**Left alone.** `github.com/pkg/sftp` 1.13.6 (GO-2026-7077, fixed in 1.13.13): an advisory in code reet does not call.
