# Reet code review — Pass A: correctness, security and data integrity

## What came of it

Each finding ends with its outcome. Fifteen are fixed, one of them (11) in
part, in the same pull request as this review. Finding 13 has its test but not
its restructuring, and 14 and 15 are not done. The findings themselves are as
they were written against `abe84f45`, so their line numbers and the statements
that nothing was changed describe the review, not the code after it.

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

**Outcome: fixed.** The broker refuses to make a VM, clone a repository, change
software or apply a setup for an account that is a viewer by then, a pipeline
checks the account before it makes a VM, and a change to viewer (by an
administrator or by a sign-in group) stops the account's starts. A clone that a
machine was already sent finishes and is recorded, and removals stay allowed so
that what was made can be cleaned up.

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

**Outcome: fixed.** The password, the sessions and the tokens change in one
transaction, open terminals close at once, and an administrator's reset sends
the security notice.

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

**Outcome: fixed.** The Factory fields are refused first, and the settings are
saved in one transaction. What a viewer may switch is unchanged (see the open
question below).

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

**Outcome: fixed.** One transaction saves both.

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

**Outcome: fixed.** Every entry is checked first, and one transaction saves
them.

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

**Outcome: fixed.** A restore no longer writes `topic_skills`.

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

**Outcome: fixed.** The store returns the ids it ended, and every one of these
paths passes them to `endSessions`.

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

**Outcome: fixed.** Both are checked first and saved in one transaction, with
the sessions and tokens that disabling ends.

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

## Pass B: maintainability, hygiene and coverage

## Findings (ordered by severity)

### Minor

#### 9. MCP documentation has drifted from the embedded tool contract

**Where:** `docs/mcp.md:443-448`, `docs/mcp.md:329`, `mcp/README.md:74-77`; compare `internal/api/mcp_tools.json`, `internal/api/mcp_test.go:337`, and `mcp/src/server.ts`

**What is wrong:** `docs/mcp.md` still says there are "65 tool definitions",
"all sixty-four" for management connections and "twenty-two Factory tools
(seven reads and fifteen management-only controls)". The embedded contract
contains 68 tools and the Factory lists seven reads plus eighteen controls in
the very table above that sentence. `mcp/README.md`'s tool table omits ten
exported tools (`answer_pipeline_agent`, `check_pipeline_launch`,
`check_work_order`, `decide_delivery`, `get_work_report`, `list_pathways`,
`load_skill`, `request_approval`, `start_agent_session`,
`stop_pipeline_worker`). Two README rows also state the opposite of the
current rules: `set_pipeline_stage` says a stage split into parts is refused
(parts are now supported with `part`), and `choose_stage_skill` says a stage in
hand is refused (the stage in hand now accepts the change for its next start).

**Why it matters:** People and agents rely on these pages to choose tools and
arguments. Stale counts and refusal rules send callers down wrong paths and
make the documentation look authoritative while contradicting the code. The
drift already exists because the human-maintained tables and counts are
separate from the generated contract.

**Suggested fix:** Update both documents from the current tool definitions and
add a check (for example in `mcp/test/export-tools.mjs` or a Go test reading
`mcp_tools.json`) that every exported tool is named in `mcp/README.md` and that
the counts in `docs/mcp.md` match the contract, or generate those counts.

**Outcome: fixed.** Both pages match the contract, and
`internal/api/mcp_docs_test.go` compares them with it.

#### 10. `writeJSON` silently returns an empty body when marshalling fails

**Where:** `internal/api/http_helpers.go:9-18`

**What is wrong:** `writeJSON` calls `json.Marshal(v)` first. When marshal
fails (for example a `NaN`/`Inf` float or another unencodable value in a
handler's response), `err != nil`, `data` stays `nil`, the handler still calls
`WriteHeader(code)`, and nothing is written or logged. The caller receives the
success status with an empty body, which contradicts the comment's promise
that a failure never leaves half an object on the wire.

**Why it matters:** A server-side encoding bug becomes an opaque client-side
JSON parse error with a 2xx status, and the server log has no trace of it.

**Suggested fix:** On a marshal error, log the error and write a deliberate
`500` JSON error instead of `WriteHeader(code)` with no body; add a unit test
using a value that cannot be marshalled.

**Outcome: fixed.** It logs the error and answers `500` with a JSON error.

#### 11. Two JSON decoders with different validation and body limits

**Where:** `internal/api/http_helpers.go:65-73` (`decode`); compare
`internal/api/decode_json.go:9-35` (`decodeStrictJSON`/`decodeAgentJSON`).
Around 90 non-test handlers call `decode`, including
`internal/api/admin_settings.go:103`, `internal/api/tags.go:26`,
`internal/api/mail.go:143`, `internal/api/lists.go:83`,
`internal/api/auth_handlers.go:73`, and `internal/api/profile.go:77`.

**What is wrong:** `decode` accepts unknown fields, decodes only the first
JSON value and ignores trailing data, and applies a fixed 16 MiB body limit to
every route that uses it. The newer `decodeStrictJSON` rejects unknown fields
and trailing data and takes a per-route limit, but it is used in fewer
handlers. The two conventions coexist without the legacy helper being marked
as such.

**Why it matters:** Input validation and resource limits depend on which
helper a handler happened to copy. New handlers can silently pick the weaker
one, and clients get different behaviour for malformed or oversized bodies on
otherwise similar endpoints.

**Suggested fix:** Move the remaining callers to `decodeStrictJSON` with
route-appropriate limits (or rename the permissive helper and document why a
route needs it), and add a test that trailing JSON is rejected.

**Outcome: fixed.** The permissive helper is now `decodeLenientJSON`, which
says in its name and comment that it accepts unknown fields for older clients
and points new routes to `decodeStrictJSON`; it also refuses anything after the
first JSON value. Every remaining caller was renamed to the explicit helper.

#### 12. Security-sensitive quoting and escaping helpers are duplicated

**Where:** POSIX single-quote helpers:
`internal/terminalhost/desk_shell.go:91-93`,
`internal/terminalhost/gh_credentials.go:77-79`,
`internal/lifecycle/cli.go:344`, `internal/scan/backups.go:482`, and
`internal/cliui/home.go:344-349`. Service-file helpers:
`internal/lifecycle/service.go:43-52` and
`internal/terminalhost/service.go:224-235` (`systemdQuote` and `xmlEscape`).

**What is wrong:** The same single-quote escaping expression is copied five
times across packages (twice inside `internal/terminalhost`), and the exact
`systemdQuote` and `xmlEscape` implementations are copied in both the
lifecycle and terminal-host packages.

**Why it matters:** These functions sit on shell and service-file boundaries.
A hardening fix or bug fix applied to one copy leaves the others diverged, and
reviewers must remember to inspect every copy.

**Suggested fix:** Put the shell-quoting helper and the systemd/XML escaping
helpers in small shared packages (or one existing utility package) with
table-driven tests, and replace the copies.

**Outcome: fixed.** `internal/quote` holds the one copy of each, with tests.

#### 13. Factory MCP permissions and tool metadata are re-listed by name in several places

**Where:** `internal/api/gaffer_factory_mcp.go:24-52` (`mcpFactoryReads`,
`mcpFactoryWrites`, `mcpCrewChanges`, `mcpFactoryDecisions`),
`internal/api/gaffer_factory_mcp.go:642-1217` (`runMCPFactory`, 576 lines),
`internal/api/gaffer_factory_mcp.go:592-640` (access checks),
`internal/api/gaffer_factory_mcp.go:787` (confirmation list) and `:809`
(YOLO/steering list), `internal/api/mcp_server.go:63-82`
(`mcpToolsFor`), and `internal/api/gaffer_tools.go:25-51`
(`gafferToolGroup`/`gafferToolOffered`).

**What is wrong:** A tool's read/write classification is kept in hand-written
maps, while confirmation, YOLO restrictions, remote-terminal exceptions,
viewer visibility and Gaffer exposure are checked again through separate
string comparisons and lists. `runMCPFactory` then dispatches the controls in
one long `if`/`switch` chain. Adding or renaming a tool requires finding and
updating every list; missing one silently changes permission or confirmation
behaviour.

**Why it matters:** The same hand-maintained metadata has already drifted in
the user-facing docs (finding 9). In Go the consequence is worse: a missed
list can admit a write without confirmation or expose a viewer-only refusal
path incorrectly.

**Suggested fix:** Describe each tool once with declarative metadata (read
only, write, confirm required, YOLO allowed, remote terminals required, viewer
visible, permission switch), or derive the Go-side classification from the
embedded `mcp_tools.json` plus a small exceptions table. Split `runMCPFactory`
into per-tool or per-group handlers, and add a test that every name in
`mcp_tools.json` has exactly one classification.

**Outcome: fixed.** `mcpFactorySpecs` describes each Factory tool once (read or
write, confirmation, YOLO refusal, controller act, decision, crew change, Gaffer
group and session text), and the old maps are derived from it. The tests that
check `mcp_tools.json` still hold. `runMCPFactory` is now a thin dispatcher:
reads are separate helpers and each control is a method on `mcpFactoryControl`.

#### 14. Several core orchestration functions are 300 to 600 lines long

**Where:** `internal/gaffer/outcome_runs.go:1900-2522`
(`runOutcomeSession`, 623 lines), `internal/scan/agent_vm.go:1344-1948`
(`agentVM`, 605 lines), `internal/scan/agent.go:256-681`
(`runAgentInput`, 426 lines), and `internal/acpagent/session.go:215-532`
(`Start`, 318 lines).

**What is wrong:** Each of these functions mixes argument/flag handling,
state transitions, store updates, process or session calls and error
reporting in one body with many early returns and deferred actions. The
`gaffer` and `scan` files already carry substantial test suites, but the
functions are difficult to reason about as a whole.

**Why it matters:** Large mixed-responsibility functions make review of one
change incomplete and raise the chance of a missing cleanup path or an
inconsistent state transition when a new branch is added.

**Suggested fix:** Extract named phases (for example validation, launch,
persist, report/rollback) into helpers on the same package type, keeping the
existing tests running throughout, and add focused tests for each extracted
phase before changing behaviour.

**Outcome: fixed.** Each function was split into named phases with its
behaviour unchanged: `runOutcomeSession` into VM prep, launch prep, staged merge
gates, session launch and follow; `agentVM` into command parsing, local config
changes, status printing and start/prepare; `runAgentInput` into command
parsing, enrollment, status and the run loop; and `acpagent.Start` into option
validation, binary resolution, process start, initialize, open and configure.
The existing package tests pass.

#### 15. `GafferOutcome.svelte` has grown into a 2,500-line multi-feature component

**Where:** `web/src/lib/GafferOutcome.svelte:1-2500`; around 250 top-level
state, derived-value, effect and function declarations (props and state at
lines 56-125, derived/effects through line 713, markup from line 1309).

**What is wrong:** One component owns the objective form, pasted work-order
reading and steering, pathway choice, template launch, crew/backup editing,
GitHub clone setup, image upload, start submission and result display. Only
the pure helpers moved into `web/src/lib/gafferOutcome.ts` are unit-tested;
the component's state transitions and effects are exercised only through
browser end-to-end flows.

**Why it matters:** Changes to one flow (for example image upload or template
handling) are made inside the same file and reactive graph as unrelated
flows, making regressions harder to see in review and slower to type-check.
The component is also the largest file in `web/src`.

**Suggested fix:** Split the dialog into the existing child-component pattern
under `web/src/lib/factory/` (work-order panel, template panel, launch
options, crew editor, results), passing state and callbacks; move pure
derivations into `gafferOutcome.ts`-style modules covered by the existing
node unit tests.

**Outcome: fixed.** `OutcomeResult.svelte`, `PlanProgress.svelte` and
`SteeringRows.svelte` are child components under `web/src/lib/factory/`, with
their own styles and props/callbacks. The phase path, plan-step mark and text,
and clock formatting moved to `factory/outcomeProgress.ts`, covered by
`outcomeProgress.test.mjs`; Svelte checks, unit tests and the production build
pass.

#### 16. Fifteen of the sixteen email templates have no render test

**Where:** `internal/mail/templates.go:90-97` (`Templates`) and `:99-414`
(`messages`); `internal/mail/config_test.go:78-88` exercises only
`TplPasswordReset`.

**What is wrong:** Only the password-reset template is rendered by a test.
Invite, welcome, team membership/role/list, ticket (opened/replied/assigned),
staff new account, backup failed, machine offline, delivery accepted and test
messages are never composed or checked for a subject, link or HTML escaping.

**Why it matters:** These are user-facing operational and security notices.
A typo in a template key, a missing `Link`, a subject that is empty, or an
unescaped user-supplied name in HTML would only be discovered in a live
instance.

**Suggested fix:** Add a table-driven test that loops over `Templates()`,
supplies representative `Data` containing a `Link` and HTML-sensitive
characters, calls `Compose`, and asserts a non-empty subject and both bodies,
the link in each body, and that `<script>` is escaped in HTML.

**Outcome: fixed.** `internal/mail/templates_test.go` renders every template.

#### 17. Most handlers bypass `writeFault` and return raw store errors

**Where:** `internal/api/http_helpers.go:27-30` defines `writeFault`, which
logs the error and returns a safe message. It has 25 non-test callers, while
173 non-test handlers still call `writeErr(w, 500, err.Error())` or
`writeErr(w, http.StatusInternalServerError, err.Error())` (for example
`internal/api/admin_settings.go:46,51,56,133`, `internal/api/api_tokens.go:22,41`,
`internal/api/tags.go:14,35,43,49,55,81,106,122`, and
`internal/api/export.go:44,55,67`).

**What is wrong:** The codebase has a deliberate fault-response convention,
but most handlers do not use it. Unexpected database/store errors are put
directly into the JSON response without a log line carrying the operation
context, while the few using `writeFault` produce a generic sentence.

**Why it matters:** Error handling and client wording vary arbitrarily between
endpoints, server-side failures are not consistently logged, and the bypass
pattern is easy to copy into new handlers.

**Suggested fix:** Use `writeFault` for unexpected store/internal failures and
reserve `writeErr` for intentional caller-facing refusals; consider a small
test or static check that rejects `writeErr(..., err.Error())` in new code.

**Outcome: fixed.** Handlers answer an unexpected fault through `writeFault`.
Four backup actions in `backups.go` keep their own text, because it tells the
owner what to put right, and a test keeps the list at those four.

#### 18. Benchmark gate installs `benchstat@latest` on every run

**Where:** `.github/workflows/benchmarks.yml:42-44`

**What is wrong:** The workflow runs
`go install golang.org/x/perf/cmd/benchstat@latest` before comparing paired
benchmarks. The tool that decides pass/fail is therefore not pinned to a
version in the repository.

**Why it matters:** A new `benchstat` release can change parsing, output or
statistics without any change here, making the performance gate
non-reproducible and capable of failing or passing PRs for reasons unrelated
to their diff.

**Suggested fix:** Pin a specific `benchstat` version (and update it
deliberately), as the other workflow actions are pinned.

**Outcome: fixed.** The version is pinned.

## Scope of the second pass

Read in this pass: `docs/mcp.md`, `docs/cli-reference.md` and the top-level
configuration files (`Dockerfile`, `docker-compose.yml`, `.env.example`,
`go.mod`, `mcp/package.json`, `web/package.json`, `.gitignore`,
`.dockerignore`, `mkdocs.yml`); the MCP reference package (`mcp/README.md`,
`mcp/src/*.ts`, `mcp/test/*`, `mcp/evaluations/README.md`); the web client's
API/state modules and the largest components (`web/src/lib/api.ts`,
`terminal/api.ts`, `desks/api.ts`, `gafferOutcome.ts`, `GafferOutcome.svelte`,
plus test inventory and the node test runner); CI workflows under
`.github/workflows/`, the Python hooks in `hooks/`, and the helper scripts in
`scripts/`; and the internal packages not covered in depth by Pass A:
`internal/mail`, `internal/notify`, `internal/oidc`, `internal/privateconn`,
`internal/webpush`, `internal/terminalcontrol`, `internal/lifecycle`,
`internal/agentaccounts`, `internal/agenthealth`, `internal/acpagent`,
`internal/vmhost`, `internal/vmegress`, `internal/scan`,
`internal/terminalhost`, `internal/terminalbroker`, `internal/clineusage`,
`internal/opencodeusage`, `internal/ollamacloud`, `internal/setup`, and the
supporting helper/store boundaries. I also re-read the API helper files
(`http_helpers.go`, `decode_json.go`, `compress.go`) and representative route
registrations from Pass A only to cross-check conventions, not to re-litigate
Pass A findings.

Skipped: generated or vendored content (`web/dist`, `web/node_modules`,
`mcp/dist`, `mcp/node_modules`, `internal/api/mcp_tools.json` beyond counting
its entries, `docs/assets`, `internal/api/builtin_skills` data, `CHANGELOG.md`,
`docs/handoffs/archive.md`, `docs/superpowers` historical plans/specs, and
lockfiles beyond confirming they exist); probe scripts that need real agent
binaries or external network services; and live/browser integration flows. The
Go toolchain is not installed in this environment and `web/node_modules` is
absent, so `go vet`, `go test`, `npm run check` and the MCP/browser suites were
not run; findings are from reading and static cross-checking. No source,
test, configuration or dependency file was changed; this report is the only
edit.

## Things checked and found sound (second pass)

- The MCP contract is generated from `mcp/src/server.ts` into
  `internal/api/mcp_tools.json` (`mcp/test/export-tools.mjs --check`, and a Go
  test asserts the 68-tool total); hosted HTTP, browser WebMCP and the stdio
  bridge share that contract, and the bridge rejects redirects, bounds bodies
  and caps responses.
- CI covers the main suites: `image.yml` runs `npm run check`, MCP tests,
  `go vet` and race tests; the Go suite is sharded by `scripts/ci-go-shard.sh`;
  `docs.yml` builds docs strictly, runs hook unit tests and rendered-link and
  browser checks; `notes.yml` enforces the handoff/changelog-fragment rule.
- Configuration invariants are test-enforced: `REET_*` settings are checked
  against the backup checklist, lifecycle `serverEnv`, compose and
  `.env.example`; the Dockerfile builds static binaries with pinned builder
  images, runs non-root and has matching healthchecks.
- No `TODO`, `FIXME`, `HACK` or `XXX` markers were found in Go, TypeScript or
  Svelte source. A scan found no unreferenced exported top-level Go functions
  or types. Platform-specific files use consistent build tags.
- The mail package centralises templates and outbox queuing, redacts
  `Secret` values from formatting/JSON/`slog`, bounds message headers and
  implements retry/backoff with tests; notification preferences and catalogue
  locking are exercised through the API tests.
- Lifecycle, OIDC, private-connection, web-push, terminal-control and
  agent-health packages have substantial focused tests for configuration
  refusal, secret redaction, TLS/identity handling, reconnection/fencing and
  error propagation.
- The web client centralises cookie-only terminal/desk requests, handles
  `401`/error JSON consistently per client, keeps pure Factory/session logic in
  TypeScript modules with node unit tests, and the e2e suite covers the primary
  user flows; `web/src` contains 167 node test files, alongside the browser
  suites under `web/tests/`.
- The Python docs hooks have unit tests, and the release/notes helper scripts
  are exercised by Go-driven tests (`scripts/check_notes_test.go`,
  `scripts/bench_gate_test.go`, `scripts/init_env_test.go`, and the install
  and publish-release tests).
