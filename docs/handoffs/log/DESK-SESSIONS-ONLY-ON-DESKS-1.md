## DESK-SESSIONS-ONLY-ON-DESKS-1: a desk session stays on its desk, without exception (2026-12-11)

Why. The owner still saw desk shells on Home and in the Sessions list. The pages filtered with `offDesks`, which knows a
desk session only from a second read of `/api/v2/desks`; when that read failed they fell back to listing every session,
and `whatWaits` deliberately put a desk approval or question back on Home and in the bell (HOME-RESUME-DESK-1, which the
owner now rejected). They asked for desk sessions only on the Desk page, with no exceptions.

What changed.

- `internal/store/store_terminal.go`: `TerminalSession.OnDesk` is read from the `desk_sessions` index in the shared
  column list, and goes out as `onDesk` on a session a desk holds. The listing still returns every session, so the Desk
  page (and the Factory) keep what they read; the mark only tells the other pages what to leave out.
- `web/src/lib/home/deskSessions.ts`: `offDesks` drops a session the listing marks (`onDesk`) as well as one named by the
  desk list, so a failed desk read cannot let one back in. The `keep` set is gone: nothing keeps a desk session listed.
- `web/src/lib/home/whatWaits.ts`: the HOME-RESUME-DESK exception is removed; a desk session never waits, whatever it
  holds. A Factory pipeline still shows as its pipeline's item.
- `web/src/App.svelte`: Jump no longer lists a session marked `onDesk`.
- `web/src/lib/home/Home.svelte`: the "On your Desks" strip no longer claims a failed read lists its shells as ordinary
  sessions. `docs/desks.md`, `docs/session-board.md` and `docs/terminal-workspace.md` say the same.

Tests. `go test ./internal/store -run TestTerminalListingMarksDeskSession` and the desk tests pass; `npm run test` in
`web/` (150 files), `npx svelte-check` (0 errors) and `npm run build` pass. Against that build, `sessions.e2e.mjs` and
`home-waiting.e2e.mjs` pass, including a failed desk read that now keeps marked desk sessions out. The unit tests cover
the listing mark and the removal of the waiting exception.

Not checked. The rest of the browser suites and the Go suite in full: `go test ./internal/api/...` hit the existing
`TestAHeldSkillThatIsSwitchedOffIsMarked` flake (it fails and passes on the untouched tree too). A session opened by its
own address still opens, desk or not: only the lists and the bell leave it out, as before.
