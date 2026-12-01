## CODEBASE-AUDIT-FIXES-1: the findings of a whole-repository audit are fixed (30 November 2026)

A read of the whole repository (bugs, security, scale, risky code without a test, speed, and code that should not exist)
found 19 things worth fixing. This entry covers them all. The Go fixes landed first, each with a test that fails without
it; the dead-code removal and the web changes landed after them as their own commits in the same pull request.

What changed.

1. **Settings reach the server** (`docker-compose.yml`, `.env.example`, `internal/lifecycle/config.go`,
   `internal/backup/restore_public_url_test.go`). The Compose file handed the container a fixed list of settings, and
   `reet install` saved another, shorter one. A setting in neither was read from `.env` and ignored: `REET_TRUSTED_PROXIES`
   (so behind a proxy every visitor shared the proxy's address, and five wrong passwords a minute for one email kept that
   account out of sign-in, the owner's included), `REET_SIGNUP`, `REET_SUPPORT_DESK`, `REET_CONTACT_EMAIL`,
   `REET_MAINTENANCE`, `REET_RELAY_MAP_URL`, `REET_REMOTE_TERMINALS` and three backup settings, plus `REET_PUBLIC_URL` and
   every `REET_OIDC_*` for `reet install`. All are added. `TestEverySettingTheServerReadsReachesAnInstalledOrComposedServer`
   reads what `serve` reads and fails for a setting either route leaves out; a short list says which are left out on
   purpose (the data folder and address, the profiler address, and the mail outbox for an installed service). AGENTS.md
   now names both tests. `REET_OIDC_CLIENT_SECRET_FILE` is a path on the installing machine: a native service can use it,
   a Compose one cannot unless the file is mounted, and the server then stops at start-up with its usual message.
2. **A slow tmux no longer closes the terminal manager** (`internal/terminalhost/manager.go`). `Manager.Run` treated a
   look at tmux that ran out of its five seconds as a real failure, closed the manager and returned; the caller dropped the
   result and nothing restarted it, while the machine kept reporting itself healthy. A look that ran out of time is now
   tried again on the next tick. The probe time is a field, so the test takes 1.5 s, not five.
3. **The fence stops worker messages over MCP** (`internal/api/fence.go`, `gaffer_worker.go`, `mcp_server.go`,
   `gaffer_factory_mcp.go`). `/mcp` is exempt from the fence gate because each tool asks for itself; sending a worker
   message did not. One `fenceRefusal()` replaces two copies of the same seven lines, and the send tool asks it too.
4. **Off-site copies are trimmed after every run** (`internal/backup/service.go`). `pruneRemotes` returned at once when the
   count kept here was 0 ("every copy"), though each destination has its own count and the Apply retention button
   already ignored the local one.
5. **A chat pane opens its stream again when the browser has given up on it** (`web/src/lib/terminal/chatStream.ts`,
   `web/tests/chat-stream-reopen.e2e.mjs`). A chat pane held one `EventSource` and left recovery to the browser. The
   browser retries only network errors: when its retry gets an HTTP error (a proxy's 502 while the controller restarts,
   a 401) it closes the stream for good, so the pane stayed on "Reconnecting to reet…" with Send off until the page was
   reloaded. A closed stream is now dropped and a new one opened after a jittered delay that starts near two seconds,
   doubles with each failure up to about thirty seconds and starts again once a stream opens; `stop()` cancels a pending
   reopen. The new browser suite answers the first read with a 502 and checks that the chat comes back; it runs in the
   phone-chat group of `terminal-browser.yml`.
6. **The sessions list reads the Factory sets once** (`internal/store/store_terminal.go`). The three sets that hide a
   Factory stage session no longer name a column of the session, so SQLite reads each once instead of per listed row.
   On a copy of the schema with 6,000 sessions, 30 outcomes and 20 goals one call went from 1,035 ms to 43 ms, with the
   same 5,820 rows in the same order and the same result for a direct link. Null ids are left out of the sets (one in a
   `NOT IN` set hides every row); the existing listing test fails without that. Nothing prunes sessions: archiving finished
   ones after some days would be the next step, and it is a product decision, so it is not done here.
7. **The Skills page's public-page check reads on the read pool** (`internal/store/store.go`, `store_skill_publish.go`). It
   loaded and hashed whole bundles in a write transaction, once per published skill. A new `withReadTx` serves it, and the
   statement counter the Skills page test uses now counts the read pool too.
8. **One rule for what is a public address** (`internal/netguard`, used by `internal/skillfetch`, `internal/objectstore`,
   `internal/backup` and `internal/gaffer`). The skill fetcher's rule and an identical copy in the object store moved to
   one small package. The AI provider check, which let NAT64, 6to4, site-local and reserved addresses through in hosted
   mode, asks it too; local-network mode keeps its own rules.
9. **A list holding a local skill is not shared** (`internal/store/store_groups.go`). `SaveAudienceList` refuses to move a
   list out of personal while it holds a skill found only on a machine (`ErrLocalSkillsStayPersonal`). A list shared before
   this rule can still be edited as long as its visibility does not change.
10. **Restore refuses while a server holds the database** (`internal/backup/restore.go`, `docs/backups.md`). After the
    command's own close, a `-wal` or `-shm` file still present means another process has the file; the command stops
    before changing anything.
11. **Dead Go code is gone** (60 files; the commits that start "Delete" and "Move" after the audit fixes). A scan that counts
    how often each declared name appears anywhere in the tree (tests, docs and config included) found 19 declarations
    nothing referenced and 93 production functions only tests called. All 19 are deleted, with the `Admin` and `Manager` flags on
    `store.MailRecipient` that nothing set or read once `AdminRecipients` was gone, and the comments that named deleted
    code. Of the 93, 43 are now out of production code: moved into `testsupport_test.go` files when every user is a test in
    the same package (store, backup, clientconfig, gaffer, lifecycle, scan, setup, softwarerun, terminalbroker,
    terminalhost, api), or deleted with the one test that existed only to call them (`cmd/reet` `healthcheck`, whose
    refused-connection case moved into `internal/health`'s test; `projectrun.RetryAttempt`; `terminalproto.FeatureSet.Raw`;
    the `terminalagent` shell-listing wrapper). Kept on purpose: methods that standard-library or framework code calls by
    name (`Init` for bubbletea, `GoString`, `UnmarshalJSON`, `MarshalText`, `LogValue`); everything another package's tests
    use (confirmed by moving each out and letting `go vet ./...` fail: `lifecycle.ServerEnv` and 22 store methods among
    them); the `oidctest` and `smtptest` helpers; `mail.Fake.SetFail`, which belongs to a double the api tests use;
    `bootWelcome`, the zero of an `iota` block; `internal/agytranscript` (no package imports it yet: it is the first stage
    of `docs/superpowers/plans/2026-11-22-agy-transcript-chat.md`); and the test-only `desk.Tab` operations, the Go twin
    of `web/src/lib/desks/tree.ts` (`docs/superpowers/plans/2026-11-16-desks.md`). A scan of the result lists only the
    four names called by the standard library or the `iota` zero as unreferenced, and 50 test-only names, each of which
    is in the kept list above.
12. **Dead web code is gone** (`BulkBar.svelte`; `removeSkill`, `removeSkills` and `removeConfirmingNoCopy` in `api.ts`;
    `setupBatchStateLabel`; `contextKeyWidth` and `CONTEXT_KEY_STEP`; and the tests that only called them). Nothing
    imported or called them: `SkillsBulkBar.svelte` replaced the bulk bar, the Skills page deletes through
    `deleteSkills`, the setup panel words a batch through `setupBatchSummary`, and the context panel's separator is the
    shared `PanelResizer`, which already handles the arrow keys, Home and End. The server routes the removed client
    functions called (`DELETE /api/skill` and `POST /api/skills/remove`) are left in place.
13. **One favourite-model read for five screens** (`web/src/lib/favouriteModels.ts`, used by Start an agent, the Home
    composer, the launch bar, Add a project and the Account page). Four of them carried their own copy of the read (a
    sequence guard, a ten-second race, a queue for stars) and the copies had drifted: an expired sign-in in the Home
    composer showed a model note instead of the sign-in screen, and the launch bar showed nothing when the read failed.
    Now a 401 goes to the page's signed-out handler, any other failure leaves "Couldn’t read your favourite models just
    now." in the picker's status line, an older answer never replaces a newer star, and a refused star or default puts
    back only its own row and shows the server's sentence when it sent one. Add a project and the Account page had no
    time limit on the read; they give up after ten seconds like the others. The launch bar's own sign-in check looked for
    a `TerminalError`, but these calls throw `UnauthorizedError`, so it never matched. The Account page keeps its own
    changes (one at a time, with the list's version) and shares only the read.
14. **No database text for strangers** (`internal/api/http_helpers.go` and seven handlers: setup, sign-up, sign-in, join,
    reset, community, public list). A small `writeFault` logs the error and sends a fixed sentence. Signed-in handlers still
    pass `err.Error()` on a 500 (about 170 sites); that is left alone on purpose.
15. **One prompt menu, one machine label, one day label** (`web/src/lib/prompts/promptMenu.svelte.ts`, `hostLabel` in
    `web/src/lib/projects.ts`, `dayLabel` in `web/src/lib/clineUsage.ts`). The saved-prompts menu a backslash token opens
    was copied into the launch bar, the Home composer, Start an agent and the chat pane, down to the error string of its
    library read; its state and keys now live once, each page says when the menu may not open and puts a picked prompt into
    its own field. `hostOf` was defined eight times with different fallbacks, so one machine could be named differently on
    different screens; `hostLabel` is the one lookup and the caller says the fallback. Session lists fall back to the
    machine's id (the Add a running session dialog said "a machine"); the launch sentence keeps "a machine", the project
    strip keeps "machine not enrolled" and the run view keeps its own phrase. The OpenCode usage page's `dayLabel` was a
    copy of the Cline page's and now uses it.
16. **`Admin.svelte` is split by section** (`web/src/lib/Admin.svelte`: 1,247 lines before, 133 after; new `AdminActivity`,
    `AdminOverview`, `AdminEnvironments`, `AdminSso`, `AdminTeam`, `AdminUsers` and `AdminSettings`, 1,240 lines in all).
    One file held the state, reads, forms and styles of eight sections. Each is now a component, moved and not rewritten,
    one commit each so any one can be dropped; `Admin.svelte` keeps the section list, the header and the status read.
    Differences on purpose: Users and Team read their data when their section is drawn, as Email already does, not at
    mount beside the status read, so each shows its own loading state for one round trip. The single sign-on status is
    still read beside the status read and handed to its panel, so the panel is there when the page first shows; a browser
    check holds that answer back for 600 ms and fails if the invite form is drawn without the panel. The three toggles of
    Instance settings (Approvals, repository maintenance, the software mirror) are read only on that page, so
    the other Admin pages no longer wait for three reads in a row before they draw. Dropped as unused: the team rollup read
    after saving settings (that page never shows it), the copy written back into `status.settings` (nothing read it) and
    `accounts` checks inside components that are only drawn for accounts. Each component carries its own copy of the
    shared styles it uses (Svelte scopes them), so the Admin styles grow a little. One old bug is kept: the phone rule for
    scanned-machine rows (`.machine-group li`, up to 560 px) sits above the rule it overrides and has never applied;
    moving it would change the phone layout, so it stays, with a comment. `App.svelte` is not split: the logic that can
    stand alone is already in `home/whatWaits.ts`, `homeWaiting.ts`, `deskSessions.ts`, `attention.ts` and
    `factory/finished.ts`, with tests, and what is left in `loadAttention` is a chain of reads (sessions, outcomes, goals,
    desks, new skills, then projects and machines, then desk panes) under one generation guard that writes three pieces of
    state; taking it out needs about eight readers passed in, and no test pins its timing, so it would move the tangle and
    not remove it.
17. **Polls stop on a hidden tab, and the Desks page keeps its newest list** (`web/src/lib/visiblePoll.ts`,
    `web/src/lib/desks/DesksPage.svelte`). Five polls ran on a hidden tab: the goal read in Gaffer's goal panel and chat
    widget, the machine list while a move is fenced, a desk pane's log status, and the machine list in the outcome plan.
    `visiblePoll` runs a poll on its interval only while the tab is visible, and once when it becomes visible again. The
    Desks page numbered none of its list reads, so a poll's older answer that landed after a rename, delete or create had
    refreshed the list put the changed desk back until the next poll; only the newest read may show its answer now, as on
    Home and the session board.
18. **Slow uploads** (`internal/api/terminal_upload.go`). The body gets two minutes of its own; a read that still runs out
    answers 408 with `upload_slow` and a sentence the web client shows as it comes.
19. **Three rare backup gaps** (`internal/objectstore/s3.go`, `internal/backup/config.go`, `internal/backup/restore.go`). The
    multipart abort runs on its own thirty seconds; the backup key is written whole to a temporary file and linked into
    place (with a plain write on a file system that has no hard links); a swap that fails at its last rename puts the old
    database and its log back.

What was checked.

- Every Go fix above has a test that fails without it, and each was seen to fail first: the settings test lists the missing
  names; the slow-tmux test was also run against the old condition; the others fail on the old code with the symptom named
  here. `go vet ./...` and `gofmt` are clean.
- The sessions query was compared with the old one on a copy of the migrated schema holding 6,000 generated sessions, for
  five direct links and for the whole visible set, as well as by the store's own listing test.
- Tests for the packages touched ran without `-race`: `internal/api`, `backup`, `gaffer`, `lifecycle`, `netguard`,
  `objectstore`, `oidc`, `skillfetch`, `store`, `terminalhost`, `cmd/...` and `web`. After the web changes landed, the
  packages whose tests read the web sources (`internal/desk`, `gaffer`, `terminalproto`, `terminalagent`, `web` and
  `scripts`) ran again and passed.
- The web tree: `npm run check` (142 test files and `svelte-check`, no errors or warnings) and `npm run build` pass. The
  chat stream's unit test fails two of its 18 cases on the old `chatStream.ts` and passes on the new one. These browser
  suites pass against the built UI, run one at a time: `chat-stream-reopen`, `start-agent`, `launch`, `desks` (about four
  minutes on its own), `chat`, `session-board`, `admin-activity`, `admin-backups`, `admin-email`, `admin-notifications`,
  `admin-settings`, `admin-system-skills`, `admin-team`, `admin-tickets`, `admin-users`, `single-sign-on`,
  `supporting-nav`, `navigation`, `inbox`, `attention-contract`, `phone-zoom` and `skill-buddy`.
- The Admin split: every non-blank line of the old `Admin.svelte` stands in the eight new files except 34, which are
  import lists, `status?.` becoming `status.`, the section wrappers, the dropped leftovers and style rules split between
  files. The agent that wrote the split also compared the DOM, computed style and box of every element in 36 Admin
  scenarios (owner and admin, desktop light and phone dark, error and empty states, 21 steps on Users) before and after
  each commit with a scratch harness that is not in the repository, and found them identical. That harness was not run
  again for this entry. The panel's timing was changed afterwards, and its browser check was seen to fail on the build
  before the change (the invite form was drawn first and the panel was missing) and to pass after it.

What was not checked.

- Nothing ran under `-race`; CI does. The finding 1 change was not run through `docker compose config` or a real
  `reet install` on Docker (neither is available here); the test reads the Compose file as text.
- The NAT64 and 6to4 cases of finding 8 are tested as address checks. No NAT64 network was available.
- The 408 answer of finding 18 is tested with a body that fails as a read deadline does, not with a real slow client.
- The full terminal browser run (`terminal.e2e.mjs`, started by `REET_BROWSER_TESTS=1`) was not run here; CI runs it.
- The browser checks added for the Desks list (an older read must not bring back a deleted desk), the launch bar and the
  Home composer (sign-in and failed favourite reads) were not run against the old pages, so they are not known to fail
  without the changes. The unit tests of the new modules (`favouriteModels`, `promptMenu`, `visiblePoll`) cannot be run
  against code that did not exist.
