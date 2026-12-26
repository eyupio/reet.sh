# Reet code review — Pass A: correctness, security and data integrity

## Scope and method

First review pass over the default branch (`main` at `abe84f45`), following the
plan's prioritised reading list: authentication and authorisation, input/file
and command boundaries, persistence and backups, terminal/agent/VM execution,
and background work/external services. I traced the important request and
background flows end to end rather than reading files only in isolation.

I did not change application source, tests, configuration or dependencies. The
Go toolchain is not installed in this environment, so I could not run `go vet`
or the Go test suite; findings are based on reading and cross-checking call
paths.

Read in depth: `internal/api/api.go`, `auth_handlers.go`, `auth_session.go`,
`api_tokens.go`, `operator_tokens.go`, `mcp_access.go`, `mcp_oauth.go`,
`mcp_server.go`, `mcp_browser.go`, `admin_users.go`, `profile.go`, `mail.go`,
`invites.go`, `sso.go`, `enrol.go`, `private.go`, `private_control.go`,
`terminal.go`, `terminal_upload.go`, `terminal_chat.go`, `terminal_create.go`,
`start_*.go`, `session_starts.go`, `session_backlog.go`, `session_isolation.go`,
`terminal_worktree.go`, `maintenance.go`, `folder_projects*.go`, `projects.go`,
`project_runs.go`, `setup_fleet.go`, `setup_profiles.go`, `software.go`,
`library_archive.go`, `backups.go`, `restore`/`export` handlers, and `store`
ownership/transaction paths; `internal/oidc`, `internal/skillfetch`,
`internal/skillbundle`, `internal/skillimport`, `internal/terminalproto`,
`internal/terminalbroker`, `internal/terminalhost`, `internal/terminalagent`,
`internal/gaffer`, `internal/mail`, `internal/notify`, `internal/backup`,
`internal/objectstore`, `internal/netguard`, `internal/scan` and `internal/setup`
were reviewed at the boundaries relevant to the list. The existing root
`CODE_REVIEW.md` was used only as prior-review context; the checks below are
against the current tree.

## Findings (ordered by severity)

### Major

#### 1. Demoting an account to viewer leaves background machine-changing work running

**Where:** `internal/api/admin_users.go:70-90`, `internal/store/store_terminal.go:239-245` and `303-321`, `internal/terminalbroker/software.go:28-48`, `internal/terminalbroker/setup.go:27-47`, `internal/api/folder_projects_github.go:448-506`, `internal/api/gaffer_pipeline_vms.go:44-101`, `internal/gaffer/outcome_runs.go:1300-1346`

**What is wrong:** Changing a role to `viewer` only calls
`UpdateUserRole`; unlike the disable branch it does not call `stopStarts`, does
not cancel clone jobs, software batches, setup batches, project runs or Gaffer
outcomes, and does not revoke the account's live machine peers. The session
reservation itself rejects viewers (`lockRemoteAgent` has
`role<>'viewer'`), but the paths that act on a machine without reserving a
session do not: `RemoteCapabilitiesFor`/`RemoteCapabilitiesRawFor` only filter
`users.disabled_at=0`, not the role, and `SoftwareApply`, `SetupFleet`,
`MakeVM`, `CloneRepo` and `runClone` use those capabilities and a live peer.
`ResumeSoftwareBatches`, `ResumeSetupBatches` and `ResumeProjectRuns` also
resume all accounts' pending batches without filtering by role, and
`advanceOutcomes` starts `runOutcome` for every account without re-checking
`chatPrincipal`. An already-running or resumed clone job can therefore still
make a VM, clone a repository and save a folder project for a viewer, and
already-running software/setup batches can still install/remove software or
write setup files on a viewer's machines. The session-start runner may also
wake VMs or perform clone/VM steps before its final reservation fails.

**Why it matters:** A read-only account is expected not to change anything on a
machine. After an admin demotes it, queued or in-flight background work can
still modify enrolled machines, create VMs and repositories, and consume host
resources. This undermines the role change as an access-control action.

**Suggested fix:** On a role change to `viewer`, stop/cancel the account's
active starts, clones, project/software/setup runs and outcomes (and close or
fence its live machine peers), or make every mutating broker operation and
background runner check that the owning account is still an active writer
before calling a machine. Add a regression test for demoting an account with a
running software or clone job.

#### 2. Credential-change paths swallow session/token revocation failures and report success

**Where:** `internal/api/profile.go:403-413`, `internal/api/admin_users.go:182-189` (compare `internal/api/mail.go:414-426`)

**What is wrong:** In `profilePassword`, the new session is created and then
`DeleteOtherSessions` is called with its error discarded (`_, _ = ...`). If the
delete fails, the handler still returns `200` and emits the "password changed"
notice while every other browser session remains signed in. The same path does
not call `s.endSessions` for the deleted session ids, so open terminal/chat
bridges are not fenced immediately. In the no-mail branch of
`adminUserReset`, `RevokeUserTokens` is also called with its error discarded
after `SetUserPassword` succeeds; a failure leaves existing API/MCP/operator
tokens live despite the password reset. That branch also does not call
`endSessions` or send the locked `security_password_changed` notice.

**Why it matters:** Password change/reset is a security action whose stated
guarantee is that other sessions and credentials stop working. Returning
success after a failed revocation leaves a compromised session or token alive,
and the caller has no way to know the guarantee was not met.

**Suggested fix:** Make password change and reset atomic with session/token
revocation where possible, check and return errors for every revocation step,
query the session ids before deleting them and call `s.endSessions(ids)` (or
`terminals.RevokeSource`) so open bridges close at once, and emit the security
notice on admin reset as the self-service reset does.

### Minor

#### 3. `mcpSettings` applies earlier changes before refusing a viewer's Factory fields

**Where:** `internal/api/mcp_access.go:204-243`

**What is wrong:** `PATCH /api/v2/mcp` saves browser access with
`SetMCPBrowser` (line 224) and may save `SetMCPEnabled` (line 229) before it
checks `if in.Factory != nil && s.role(r) == "viewer"` at line 235. A viewer
sending `{"enabled": false, "factory": {...}}` receives `403` but the
`enabled` and browser-access changes were already written; the event is not
recorded because execution returns early. A database error from
`SetMCPFactoryAccess` at line 239 likewise leaves the earlier writes committed.

**Why it matters:** A refused request can silently change account MCP settings,
and the UI/server state disagrees with the response. The route also has no
`requireWriter` gate, so viewer handling depends entirely on these later checks.

**Suggested fix:** Validate all fields and role restrictions before writing,
then persist browser settings, the enabled flag and Factory access in one store
transaction. If viewer access to the `enabled`/browser flags is not intended,
wrap the route in `requireWriter` and keep the read-only viewer behaviour for
`mcpStatus`.

#### 4. Profile name and profile settings are not saved together despite the comment

**Where:** `internal/api/profile.go:319-332`

**What is wrong:** The handler calls `UpdateUserName` and then
`SaveProfileFor` as two separate store operations. The comment says "the name
and the profile are saved together", but if the second write fails (for
example a busy/locked database) the response is `500` after the name has
already changed, with no audit event recorded for the partial change.

**Why it matters:** A failed save can leave a partial state that the caller
believes was rejected, and the audit trail does not reflect the change that
was applied.

**Suggested fix:** Add a store method that updates the user name and profile in
one transaction, or make the second write failure roll back the name; record
the audit only after the transaction commits.

#### 5. Notification preference/default updates partially apply invalid requests

**Where:** `internal/notify/notify.go:364-385` and `421-440`

**What is wrong:** `SetPreferences` and `SetDefaults` loop over the submitted
slice and call `SetNotificationPref` / `SetPlatformNotifyDefault` one row at a
time. If a later entry has an unknown key, a locked kind, an invalid mode, or a
database error, earlier entries have already been saved even though the
handler returns an error.

**Why it matters:** A rejected settings save can still change some notification
choices, and a client retry may produce a different result depending on the
order of entries.

**Suggested fix:** Validate every entry first, then write all accepted entries
in a single store transaction (a batch helper for preferences and defaults), so
a refused save changes nothing.

#### 6. A crafted library restore can write global curated-topic mappings

**Where:** `internal/store/store_users.go:1280-1297`

**What is wrong:** `RestoreSnapshotFor` trusts `tag.Source` from the uploaded
snapshot. When `source == "topic"` it inserts `(tag_id, skill_id)` into the
global `topic_skills` table. A writer can POST a crafted snapshot to
`/api/restore` (or restore a crafted user backup) with a tag named after a
curated topic and an arbitrary skill id, attaching that skill to the global
topic for every account. `topic_skills` has no user scoping; the daily topic
sync may later clear entries for topics it refreshes, but with topics disabled
or until that sync runs the row persists.

**Why it matters:** Account-supplied data can alter shared catalogue state
used by other accounts, crossing the intended per-account ownership boundary.

**Suggested fix:** Do not derive global `topic_skills` rows from a user
snapshot. Restore only the user's `skill_tags`; if a topic tag is to be
recognised, validate it against the existing curated topic mapping instead of
inserting into `topic_skills`.

#### 7. Ending or resetting browser sessions does not immediately revoke live terminal/chat bridges

**Where:** `internal/api/profile.go:471-481`, `internal/api/profile.go:491-497`, `internal/api/admin_users.go:182-187`, `internal/api/mail.go:414-425`

**What is wrong:** `profileEndSession` and `profileEndOtherSessions` delete
session rows without calling `s.endSessions(...)`, and `adminUserReset` /
`resetPassword` delete sessions through the store without calling
`s.endSessions` either. `signOut`, admin disable/delete and SSO back-channel
logout do call `endSessions`, which calls `terminals.RevokeSource` to close
terminal and chat bridges immediately. Bridge revalidation limits the window
(about 5 s for terminal attachments, 15 s for chat SSE, faster for Gaffer
turns), but the terminated session's live connection is not immediately
fenced, and its Gaffer/conversation streams may see one more event before the
next validation.

**Why it matters:** Security-sensitive session termination should close
authorized streams immediately, not rely on a periodic revalidation timer, and
the discrepancy between sign-out and session/session-reset paths is easy to
miss in future changes.

**Suggested fix:** Capture the affected session ids before deleting them and
call `s.endSessions(ids)` from all session-ending/reset paths, or have the
store return the deleted ids so the API layer can fence sources consistently.

#### 8. Admin user update applies role and disabled changes as separate writes

**Where:** `internal/api/admin_users.go:70-109`

**What is wrong:** `adminUserUpdate` writes `UpdateUserRole` first and
`SetUserDisabled` afterwards in separate calls. If the second write fails, a
request that included both fields returns `500` after the role change has
committed. The same ordering means a request that both demotes to viewer and
disables performs the role change before `stopStarts` is called for the
disable path, leaving a shorter window where background work starts before
the disable check takes effect.

**Why it matters:** The two fields are one administrative action over the same
account, and a failed update can leave a mixed state that the response does
not acknowledge.

**Suggested fix:** Validate both fields first and persist role, disabled state
and session/token revocations in one store transaction (or at minimum write
`disabled` first when both are supplied and document the partial-failure
behaviour).

## Uncertain or decision-needed

- Whether a viewer is intentionally allowed to toggle the account-wide MCP
  `enabled` / browser-access switches (`internal/api/mcp_access.go:188-243`)
  needs a product decision. The handler has explicit viewer handling for
  `browserScope`, suggesting read-only accounts are allowed to manage read
  access; if not, wrap the route in `requireWriter`.
- `RestoreSnapshotFor`'s treatment of `tag.Source` is clearly user-controlled
  input, but the practical impact depends on whether topic synchronisation is
  enabled on the deployment; the recommendation above is to remove the
  cross-account write rather than rely on the next sync.
- The `endSessions` gap in finding 7 is bounded by periodic revalidation on the
  broker/chat paths; it is a defence-in-depth issue rather than a permanent
  unauthorised connection.

## Checks that looked sound

- Sign-in/sign-up/setup/invite/join: email normalisation and `ValidEmail`, password
  length bounds, rate limiter keying (per IP/address/email), disabled-account
  rejection, and bootstrap-token setup behaviour are consistently applied.
- Session cookies are `HttpOnly`, `SameSite=Lax`, `Secure` behind TLS/configured
  HTTPS origin; session/token values are random and stored hashed.
- Trusted-proxy client IP parsing walks `X-Forwarded-For` right to left,
  rejects wildcard CIDRs, unmaps IPv4-mapped addresses, and does not trust
  forwarded headers from non-proxy peers.
- OIDC uses state/nonce/PKCE, restricts JWT algorithms to RS256/ES256, checks
  issuer/audience/expiry, guards provider/JWKS addresses against link-local and
  metadata ranges, and limits redirects.
- API route wrappers largely enforce accounts/browser/writer/admin/owner and
  origin checks; operator-token routes are allow-listed by method+pattern and
  admin-target checks prevent changing the owner or peer admins.
- Terminal protocol decoding is strict (size bound, UTF-8, duplicate-key and
  unknown-field rejection, validation of paths/ids/dimensions); terminal
  attachment tickets are single-use, short-lived, bound to login, account,
  session and generation, and revalidated on lease renewal.
- Worktree, clone and upload code checks symlinks, ownership, path boundaries,
  file types, size/entry quotas and fingerprint/count preconditions; git and
  tmux invocations use argument vectors, hardened environments and hooks
  suppression; shell-quoted paths in pane logs/desk wrappers are constrained.
- Archive import is bounded in body, unpacked size, entries and per-file size;
  entry paths are checked for traversal/absolute paths and validated again by
  `skillbundle`; backup import verifies the staged digest and SQLite integrity
  again before swapping and keeps a safety copy.
- Skill fetching and object-store destinations apply public-address guards
  (including proxy checks), redirect restrictions and body caps; S3 `Get`
  now reads `maxObject+1` to detect oversized/truncated bodies.
- List/group/folder/project ownership queries are generally scoped by
  `user_id`/`owner_id`, and sensitive mutations use optimistic versions or
  store-level transactions.
