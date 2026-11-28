## ACCESS-AUDIT-1: Sign-in lockout, reset mail flood, the audit trail's source and the `latest` image (2026-11-28)

Four findings from an audit of who can get in and what is recorded.

**What changed**

- **Sign-in lockout** (`internal/api/auth_handlers.go`, `signIn`). The hourly cap on failed sign-ins per email from any
  address (`accountLimiter`, 100 an hour) was taken before the password was checked and refused even the right one, so
  about 100 wrong guesses an hour kept an account, the owner's included, out. It is now charged after the check, for a
  failure only, and once full refuses wrong passwords only. The two per-address limits are unchanged and are still
  taken before the check, so attempts made at once cannot slip past them. Wrong password, unknown email and a disabled
  account still share one path (`failed`) and one answer, before and after the cap.
- **Reset mail** (`internal/api/mail.go`, `forgotPassword`; `forgotLimiter` in `internal/api/api.go`). One email is
  sent at most five reset mails an hour, whoever asks. Past that the answer is the usual 200 and nothing is sent.
- **The audit trail's source** (`internal/api/events.go`). `eventSource` takes the source from how the request signed
  in: `mcp` when the `/mcp` endpoint's own dispatch made the call (`mcpDo` puts the connection name in the request
  context under `mcpClientKey`, and no longer sets headers), `token` for a personal API token, `ui` otherwise.
  `X-Reet-Source: mcp` and `X-Reet-Client` from outside are kept only as `claimedClient` in the detail. 50 handlers that
  wrote `"ui"` directly now call `eventSource(r)`. `token` is added to the `reet_list_events` source filter
  (`mcp/src/server.ts`, regenerated `internal/api/mcp_tools.json`).
- **Lost audit rows.** `server.event`, the scan row in `skill_import.go` and the folder-browse row in
  `terminal_browse.go` log a failed write always, not only with `REET_LOG=debug`.
- **Retention** (`cmd/reet/main.go`). `REET_EVENTS_KEEP_DAYS`: 365 when unset, `0` keeps activity for ever, anything
  else that is not a whole number of days stops the start. It is in the backup checklist, `serverEnv`,
  `docker-compose.yml`, `.env.example`, the README table and `reet --help`.
- **Image tags** (`.github/workflows/image.yml`). `latest` moves only on a version tag with no prerelease suffix; main
  publishes `dev` and `sha-<short>`. The metadata action's own `latest` rule is switched off so the rule is the one
  written there.
- Docs: `SECURITY.md` (the limits, the audit trail's sources and their limits, retention, which image is which),
  `README.md`, `docs/mcp.md`, `mcp/README.md`, `.env.example`.

**Why this shape.** Each fix reuses what was there: the same limiter type, the request context that already carries
the user and the API-token mark, the same prune. No new dependency, table or abstraction.

**What an operator will notice**

- Changes made with a personal API token, the stdio MCP bridge included, show as `token` in Activity where they showed
  as `ui` or `mcp`. With `REET_AUTH=token` the bridge's changes show as `ui` with `claimedClient: "mcp"`, because that
  mode has one credential and cannot tell callers apart.
- `latest` stays on the image it has now until the next stable release is tagged. It then moves to that release.

**Checked**

- `go build ./...` and `go vet ./...`.
- `go test ./internal/api/... ./internal/auth/... ./internal/backup/... ./internal/lifecycle/... ./internal/store/...
  ./cmd/...`: see "Not checked" for one failed run.
- `cd mcp && npm test`: 18 of 18, with the tool contract regenerated.
- New or changed tests: `TestSignInFailuresHaveAnHourlyCapPerAccount` (the right password past the cap signs in, a
  wrong one and an unknown email get the same 429), `TestResetMailsHaveAnHourlyCapPerEmail`,
  `TestAnEventsSourceIsHowItsRequestSignedIn`, `TestEventsAreKeptForTheDaysSet`. `TestMCPTidyTools` still finds the
  connection name on an `mcp` row.

**Not checked**

- The first full run of the Go command failed once in `internal/api` and the failing test's name was not captured
  (only the end of the output was kept). The Go code did not change afterwards. It was then hunted and not seen
  again: `internal/api` passed 11 more times with `-count=1` before `main` was merged in. Eight of those kept a full
  log: four plain runs, one inside the whole six-package command (the conditions of the failed run), one with
  `-shuffle=on` (seed not printed on a pass), one with `-shuffle=20261128`, and one with `-race -timeout=40m` as CI
  runs it (1811 s, no race reported). Two of the plain runs ran beside another run to load the machine. After the
  merge the whole command passed again. The cause was not found, so nothing is added to `flaky-tests.md`: there is
  no test to name.
- The image workflow was not run: the tag rule was read against the metadata action's documented inputs only.
- No browser check: nothing under `web/` changed. Activity shows the source as text, so `token` appears as it is.

**Known limits**

- The hourly cap no longer stops a right guess. What bounds guessing at one account is the per-address limits (5 a
  minute per address and email), so an attacker with many addresses is slowed less than before. This is the cost of not
  letting anybody lock an account out; `SECURITY.md` says so.
- 16 events written with no request in scope still say `ui` whoever asked: software and setup batches, terminal launch
  and upload, worktree and branch clean-up, folder project add and remove (`folder_projects.go:428`,
  `folder_projects_github.go:311`, `session_isolation.go:235`, `setup_fleet.go`, `software.go`, `terminal.go:532`,
  `terminal_upload.go`, `terminal_worktree.go`), plus `folder-browse` and `worktree-base`.
- `X-Reet-Source: scan` still chooses between the `scan` and `import` sources on `/api/import` and in the request log.
  Any caller allowed to import can pick either label. Left as it was.
- Two `AddEventOnceFor` calls in `session_isolation.go` and the CLI's fence rows in `cmd/reet/backup.go` still drop a
  failed write without logging.
- A sixth reset request in an hour is told a mail is on its way, as every request is, and gets none.
