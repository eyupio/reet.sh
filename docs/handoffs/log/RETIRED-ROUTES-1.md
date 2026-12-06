## RETIRED-ROUTES-1: six shelf routes answer 410 with what to call instead, and the job-based sync's last pieces are gone (5 December 2026)

Why. `DELETE /api/skill`, `POST /api/skills/remove` and four other shelf routes still ran their own removal and linking
code beside `POST /api/v2/skills/delete`, and a script that called one got a confusing refusal such as a 409 about a
missing copy (finding G-9). The job-based sync had also left a queue route that only refused, a `runs` and `targets`
pair in the sync state that were always empty, a `keep_synced` flag nothing read, a connector `scan` job nothing sent
(A-16), and a terminal skills install route no client called (D-6).

What changed.

- `DELETE /api/skill`, `POST /api/skills/remove`, `PATCH /api/skills`, `POST /api/skill/refresh`,
  `POST /api/skill/resolve` and `POST /api/skill/install-copy` answer 410 through `shelfRouteRemoved`
  (`internal/api/library_skills.go`) and change nothing. Their handlers, `bulkAction` and `Store.ResolveFor` are deleted.
  `PATCH /api/skill` and `POST /api/skills` stay.
- `POST /api/v2/sync/jobs` joins the `syncEngineRemoved` list; `queueSyncJob` and `Store.QueueSyncJob` are deleted.
  `PATCH /api/v2/sync/jobs` (cancel) stays.
- `POST /api/v2/terminal/sessions/{id}/skills/install`, its handler and `addSessionSkill` in
  `web/src/lib/terminal/api.ts` (with `SkillAdded` and `withTimeout`) are deleted.
- `GET /api/v2/sync` no longer carries `runs`, `targets` or `agents[].keepSynced`. The `keep_synced` column stays in
  `sync_agents`, unread; there is no migration. The `keep-sync-on` and `keep-sync-off` actions are refused like any
  unknown action, and enrolment no longer sets the flag.
- The connector no longer has a `scan` job kind; an unknown kind takes the `default` branch.
- `PATCH /api/tag` is no longer in the MCP allow-list (the route itself is unchanged).
- `controlSyncAgent` records every accepted action for an account's own machine, so its comment and switch are gone.

Checked.

- `TestRetiredShelfRoutesSayWhatReplacesThem` failed first (409 `no-copy`) and passes: six 410s naming
  `POST /api/v2/skills/delete`, the sync jobs route 410, the skill still listed, and no `runs`, `targets` or
  `keepSynced` in `GET /api/v2/sync`.
- Tests that set up through a removed route moved to `POST /api/v2/skills/delete` (`TestDeleteFromTheSkillsPage`,
  `TestTagsAndEvents`, `TestBulkTagAndDelete`, the `skills_v2_test.go` delete and undo tests, and the written-skill
  refusal, which now also checks the shelf row is untouched). Tests of the refresh, resolve, install-copy, bulk-stage and
  old-Remove messages (`TestManualRefreshReportsChange`, `TestOldRemoveWithoutCopyNeedsConfirm`,
  `TestOldRemoveRefusalNamesAFewAndCountsTheRest`) went with their handlers; the no-copy refusal stays covered by
  `TestSkillsPageDeleteNeedsConfirmWithoutCopy`.
- `terminal_skills_install_test.go` became `terminal_skills_catalogue_test.go`: only the install-route tests were
  dropped, and the session skills list tests and the fixture other tests use were kept.
- `go build ./... && go vet ./...`, `go test ./internal/api ./internal/store ./internal/scan`, `npm run check` and
  `npm test` in `web/`.
