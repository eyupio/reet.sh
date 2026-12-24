# Reet Code Review

## What the project is

reet.sh is a self-hosted control plane for running coding agents across several machines. It ships as one Go 1.27 binary (`cmd/reet`) with an embedded Svelte/TypeScript interface (`web/`), a SQLite database, an optional stdio MCP bridge (`mcp/`) and a machine agent written in the same binary. Its main jobs are managing a shared skill library, connected machines and terminals, saved desks, setup copies, encrypted instance and per-person backups, microVMs, and the Factory/Gaffer pipeline assistant.

The backend is split into focused packages under `internal/`: `api` holds HTTP, WebSocket and MCP handlers; `store` owns the SQLite schema, migrations and data access; `auth`, `oidc`, `syncproof` and `privateconn` cover credentials and transport; `terminalhost`, `terminalagent`, `terminalbroker`, `terminalproto`, `terminalcontrol`, `vmhost` and `vmegress` implement remote terminals and VMs; `skillfetch`, `skillimport`, `skillbundle`, `scan` and `setup` handle skill and configuration import/export; and `backup`, `sealed` and `objectstore` handle encrypted backups and escrow. `image.yml` runs web checks, MCP checks, `go vet` and race tests in six shards.

## What I reviewed

I read the README, `PRODUCT.md`, `AGENTS.md`, `CONTRIBUTING.md`, `go.mod`, CI workflows and the main package layout. I inspected the Go server packages with emphasis on trust boundaries, authentication/session handling, filesystem and process execution, SQL and migrations, backup/restore, protocol decoding, and concurrency. I also checked the frontend only at the top level for obvious rendering sinks (`{@html}` appears only for static logo/style markup); I did not audit all 531 frontend source files or all 183 browser tests in depth.

The Go toolchain is not installed in this environment (`go: command not found`), and `web/node_modules` and `mcp/node_modules` are absent, so I could not run `go vet`, the Go test suite, or the npm checks. Every finding below is based on reading the code and cross-checking the call paths; no application code was changed.

## Five things most worth fixing first

1. **`internal/api/software_mirror.go:187`** — The private software artifact download authenticates only the machine secret and skips `tokenStillLive`, so a machine enrolled with a revoked personal API token can keep downloading from the controller mirror.
2. **`internal/api/admin_users.go:91-103`** — Disabling an account ends sessions and tokens but does not stop in-flight session starts; delete does call `stopStarts` (`admin_users.go:123`).
3. **`internal/api/profile.go:179-225`** — `profileSave` writes the account name before validating later fields such as `theme` and `dateFormat`, so a rejected request can still change the name.
4. **`internal/api/profile.go:80-121`** — The viewer check covers only `name`, `defaultClineSource` and `chatAgents`; a read-only viewer can still change launch defaults, Gaffer standing/auto-merge, worktree defaults and Factory remove modes.
5. **`internal/api/admin_settings.go:107-161`** — Several settings are written one at a time before later fields are validated; the same non-atomic multi-key pattern appears in `yolo_settings.go`, `branch_prune_settings.go`, `maintenance.go` and `software_mirror.go`.

## Findings

### Blocker

None found.

### Major

#### 1. Private software artifact endpoint ignores revoked personal API tokens

**Where:** `internal/api/software_mirror.go:174-196`

`privateSoftwareArtifact` calls `AuthenticateRemoteAgent` and checks `agent.ParentID`, but never calls `s.tokenStillLive(r, uid, agent)`. Every other private route does check it: `privateHello` (`internal/api/private.go:141`), `privateControl` (`internal/api/private_control.go:64`) and `privateTerminalData` (`internal/api/terminal.go:766`). `tokenStillLive` exists specifically to require a live personal token for machines enrolled with `EnrolledByToken` (`internal/api/enrol.go:210-224`), and the security documentation says such a machine needs the token on every connection so revoking the token cuts it off.

When the mirror is enabled, a machine whose personal token has been revoked—or whose token belongs to another account—still has its long-lived enrollment secret and can fetch `/private/v1/software/artifact/<digest>` directly over the private transport. `cutTokenMachines` revokes terminal connections, but this route does not depend on a live control connection. The artifact is pinned and verified, so impact is limited, but it breaks the revocation guarantee.

**Suggested fix:** call `s.tokenStillLive(r, uid, agent)` after `AuthenticateRemoteAgent` and return `tokenRefusal` on failure, using the returned `uid` (currently discarded). Because `internal/terminalagent/agent.go:1050-1060` deliberately strips `X-Reet-Token` in `mirrorHeaders`, also forward the token on that request when present, and add a test for a token-enrolled machine with a revoked token.

#### 2. Disabling an account leaves in-flight session starts running

**Where:** `internal/api/admin_users.go:91-103` (compare `internal/api/admin_users.go:123`)

The disable branch ends existing browser sessions, revokes API/operator tokens and cuts token-enrolled machines, but does not call `s.stopStarts(target.ID, accountStopWait)`. The delete path does call it at line 123. A start held in `sessionStarts` can be waiting on a clone, a VM wake or a skills/YOLO question for up to `startPauseWait` = 2 hours (`internal/api/start_end.go:22-23`), and `runSessionStart` (`internal/api/session_starts.go:566`) never re-checks whether the account is still active before it sends the create to a machine.

A user disabled while a start is between steps can therefore still cause a new terminal/chat to be created on a machine after the account has been disabled. The same window applies when an account is downgraded away from a role that was allowed to start work.

**Suggested fix:** call `s.stopStarts(target.ID, accountStopWait)` in the disable branch (and consider doing it before revoking tokens so pending starts get the stop signal), and add a disabled-account check in the runner before `beginLaunch`/creating the session.

### Minor

#### 3. Profile save can partially apply a request that fails validation

**Where:** `internal/api/profile.go:179-269` (name write at `186`; later validation at `193-225`, `255-269`)

The handler updates the account name via `UpdateUserName` at line 186 before it validates `theme` (193-202), `timezone` length (204-209), `dateFormat` (213-225), `factoryRemoveMode` (255-262) and `factorySessionEndMode` (263-270). A request such as `{"name":"New","theme":"nope"}` returns `400` but has already committed the new name, and no audit event is written for the partial change. The comment at line 84 says all new defaults are validated before applying changes, which is not true for these fields.

**Suggested fix:** validate every field before any write, then persist the name and profile in one store transaction so a refused request changes nothing.

#### 4. Viewer accounts can change writer-only profile settings

**Where:** `internal/api/profile.go:50-121` and `243-310`

`PATCH /api/v2/profile` is not wrapped in `requireWriter`, and the handler rejects viewers only for `name`, `defaultClineSource` and `chatAgents`. A viewer can still set `defaultTool`, `defaultModel`, `defaultEffort`, `defaultBaseBranch`, `worktreesByDefault`, `pullLatestByDefault`, `gafferStanding`, `gafferAutoMerge`, `terminalRemoveOnClose`, `factoryRemoveMode` and `factorySessionEndMode`. The inline message at line 81 says read-only accounts can change display preferences, not writer settings, but the code does not enforce that distinction.

**Suggested fix:** for viewers, accept only the display-preference fields (theme, timezone, date format, shelf view, cards, Gaffer animation/compact) and return `403` for any launch/worktree/Factory/Gaffer-standing change; add a handler test.

#### 5. Multi-key settings writes are not validated first and not transactional

**Where:** `internal/api/admin_settings.go:107-161`, `internal/api/yolo_settings.go:64-73`, `internal/api/branch_prune_settings.go:64-78`, `internal/api/maintenance.go:112-130`, `internal/api/software_mirror.go:99-117`

`adminSettings` writes `refresh_enabled`, `topics_enabled`, `link_lists_enabled` and `rollup_individual` before validating `pruneServerEnvironmentsDays` (line 151). Passing an out-of-range prune value returns `400` after the earlier settings are already stored. The other handlers iterate a `map[string]string` and call `SetSetting` once per key, so a failure part-way leaves an inconsistent set (for example `terminal_allow_yolo` set without its audit timestamp, or mirror enabled with a stale preference).

**Suggested fix:** validate all inputs before writing, then add a store helper that writes all keys in one transaction (`INSERT ... ON CONFLICT` or a batch statement) and use it from these handlers.

#### 6. Backup copy leaks file descriptors while walking a tree

**Where:** `internal/scan/backups.go:311-355` (`defer in.Close()` at line 342)

`copyTree` uses `filepath.WalkDir` and defers closing each source file inside the callback. The deferred closes do not run until the callback finishes walking the whole tree, so every copied regular file stays open until `copyTree` returns. A large skill tree can exhaust the process's file-descriptor limit and fail the backup with an unrelated error; even below the limit it holds unnecessary handles during a long copy.

**Suggested fix:** close the source file in a small helper per file (or explicitly close after `io.Copy`) so only one source file is open at a time.

#### 7. S3 `Get` silently truncates bodies without `Content-Length`

**Where:** `internal/objectstore/s3.go:436-453`

`Get` rejects a response with `ContentLength > MaxObjectBytes`, but if the server omits `Content-Length` (chunked transfer), it reads `io.LimitReader(resp.Body, MaxObjectBytes)` and returns the truncated bytes with `nil` error. Callers such as backup restore later verify the sealed digest, which catches most corruption, but the object-store contract is wrong and any future caller that does not re-hash would accept partial data.

**Suggested fix:** read with `io.LimitReader(resp.Body, MaxObjectBytes+1)`, return an explicit error when more than `MaxObjectBytes` bytes arrive, and keep the existing size check for early rejection.

#### 8. Browser MCP tool list and call path do not share one allow-list

**Where:** `internal/api/mcp_browser.go:36-58` and `60-93`; compare `internal/api/mcp_server.go:65-85`

`mcpToolsFor` excludes `mcpSetupTool` tools for viewers at `mcp_server.go:77`, but `mcpBrowserTools` filters only worker, context, factory and buddy tools, so a viewer is offered setup tools that `executeMCPSetups` then rejects (`internal/api/mcp_setups.go:25-28`). More importantly, `mcpBrowserCall` validates only the JSON schema and never checks whether the named tool would have been offered by `mcpToolsFor(access)`; it relies on each dispatcher to re-check role and scope. Today `reet_compare_setup` is marked `readOnlyHint: true` and can be called from a read-scope connection even though it contacts machines and writes remembered comparison rows (`internal/api/mcp_setups.go:137-146`).

**Suggested fix:** derive the permitted tool set once from `mcpToolsFor(access)` and enforce that same check in both `mcpBrowserTools` and `mcpBrowserCall`; treat compare as a write or explicitly document its persistent side effect for read connections.

#### 9. Email address validation accepts addresses that mail delivery rejects

**Where:** `internal/api/auth_handlers.go:76-80`, `internal/api/auth_handlers.go:151-155`, `internal/api/invites.go:26-30`; contrast `internal/mail/message.go:60-70`

Account setup, signup and invitation validate only `strings.Contains(email, "@")` and a length cap, so values like `a@` or `not@valid@example` are accepted and stored. When an invite or password-reset message is later rendered, `mail.Encode` uses `net/mail.ParseAddress` and returns a `PermanentError`, which the queue records as bounced. The person then has an account that can never receive password-reset or notification email.

**Suggested fix:** share one address parser using `mail.ParseAddress` (requiring a bare address with non-empty local and domain parts and no whitespace) across setup, signup, invite and join, and reject invalid addresses before creating the account or invite.

#### 10. Direct test coverage is missing for two small trust-boundary packages

**Where:** `internal/skillbackup/skillbackup.go`, `internal/ownfolders/ownfolders.go` (no `_test.go` files in either package)

`skillbackup.Read` and `Check` validate portable recovery copies before files are written, and `ownfolders.ValidName`/`Has` gate which machine skill-folder names may be removed. Both are small and currently have no package-level tests; their behaviour is only exercised indirectly, if at all. A regression in path/name validation here would be easy to miss.

**Suggested fix:** add table-driven tests for invalid recovery copies (wrong version, missing fields, digest mismatch, blocked files, oversized input) and for `ownfolders.Has`/`ValidName` path and name edge cases.

### Nit

- `internal/api/profile.go:275` and equivalent code elsewhere use the older `strings.TrimSpace` validation style rather than one shared profile validation helper; not a defect by itself, but it is why the checks above are easy to split across the handler.
- The repository documents a number of intentional limits in `shortcut:` comments, notably `internal/vmhost/host.go:55` (root-hosted VMs sharing the `nobody` user), `internal/vmhost/work.go:417` (git settings keys copied into a VM) and `internal/vmegress/proxy.go:506` (no half-close in the proxy). These are documented trade-offs, not newly discovered defects.
