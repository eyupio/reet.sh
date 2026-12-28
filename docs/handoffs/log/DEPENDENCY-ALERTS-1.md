## DEPENDENCY-ALERTS-1: Patch vite and klauspost/compress (28 December 2026)

**Why.** GitHub reported two vulnerable dependencies on `main`, one critical and one high.

**What changed.**

- `vite` 8.3.5 to 8.3.7 (critical, GHSA-p4f5-76q4-ffq7): anyone who could reach a dev server opened to the network could run code
  on it. The scripts here bind to 127.0.0.1, and a released reet does not contain vite. The fix itself is in rolldown, now 1.2.19.
- `github.com/klauspost/compress` 1.19.1 to 1.20.2 (high, GHSA-fpmh-frq8-7rj8): a crafted zstd frame made the decoder panic. reet
  gets it through the private connection's Tailscale library.

**Checked.** `npm audit` went from one critical to none, and `govulncheck` no longer lists the zstd panic. A clean `npm ci`, the web
build, tests and type check pass, as do `go build ./...` and the private connection's tests.

**Not checked.** The alerts page cannot be read from a cloud session, so the two were matched by severity against the OSV
database: they are the only critical and the only high advisory for the locked versions.

**Left alone.** `govulncheck` also lists `golang.org/x/net` 0.61.0 (fixed in 0.64.0; reet calls the slow path in
`internal/vmegress/rules.go`) and, not called by reet, `github.com/pkg/sftp` and `golang.org/x/crypto`. None of them was one of the two.
