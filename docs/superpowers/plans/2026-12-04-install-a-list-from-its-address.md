# Installing a list from its address Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A list's public address (`/l/<slug>`) installs with the skills CLI, and a signed-in writer on any reet can add a list from another reet's address after a preview.

**Architecture:** The address gets an agent-skills index beneath it, in the shape `hostedIndex` already writes, listing only published skills hosted on this instance. Reading another reet's list reuses the guarded fetcher: the public list JSON gives one `url` per skill, each rebuilt into a `ref.Ref`, and the add goes through the same shelf code Add all uses. A skill hosted on another reet is a well-known source with a path.

**Tech Stack:** Go (`internal/api`, `internal/store`, `internal/skillfetch`, `internal/ref`), Svelte 5 + TypeScript (`web/src/lib`), `node:test` unit tests and browser suites in `web/tests`.

**Spec:** `docs/superpowers/specs/2026-12-04-install-a-list-from-its-address-design.md` (approved). Read it with this plan.

## Global Constraints

- The CLI command uses `SKILLS_CLI` (`skills@1.7.4`, `web/src/lib/install.ts`). The page never offers `--all`; it offers the plain command and `--skill '*'`.
- https only, public addresses only, redirects stay on the host, every body capped (`internal/skillfetch/guard.go` unchanged). The list read is capped at 1 MiB. One import is at most 200 skills, refused above that, never truncated.
- Every ref from another server is rebuilt from the skill's `url` alone through `ref.ParseListEntry`; its `id`, `sourceType` and name are ignored (`upsertForRevive` is first-writer-wins on `skills.id`).
- A hosted skill counts as "on this instance" only when its stored host is this instance's own (the request host or the host of `s.publicOrigin()`).
- Copy: British spelling, plain words, no em dashes. Colours from the tokens in `web/src/app.css`, sizes in px, 44 px touch targets on coarse pointers; check light and dark at 390 px and desktop.
- `web/src/lib/api.ts` takes no new import. No new `REET_*` setting. Do not edit `CHANGELOG.md` or `handoff.md`. Do not name other products reet was compared with.
- Worktrees have no `web/node_modules`: `npm ci` in `web/` first. Browser suites: `cd web && npm run build`, `npx vite preview --host 127.0.0.1 --port N --strictPort`, `REET_UI_URL=http://127.0.0.1:N node tests/<name>.e2e.mjs`; stop the preview by PID, never `pkill`.
- Commit subjects are an imperative sentence with no prefix. End every commit message with the two attribution lines the session gives.

## Review Focus

1. A hosted skill with an empty description or no files: the CLI rejects the whole index if one entry is invalid, so such a skill is left out (Task 1).
2. An address pasted with a trailing slash, an upper-case host, `http://`, or a query string: normalised or refused with a plain sentence (Task 4).
3. The same list pasted twice: the preview says 0 new and the add answers `added: 0` without error (Task 5).
4. A skill whose name the library already has under another source: left alone and counted in `skipped`, and the page says so (Tasks 5, 6).
5. An address on this instance for a list the person cannot read: "could not read that list", never the list's name (Task 5).

## File Structure

| File | Responsibility |
| --- | --- |
| `internal/api/list_index.go` (new) | the two index routes, `listIndexEntries`, `ownHost` |
| `internal/api/list_import.go` (new) | preview and add handlers, hash, kind labels |
| `internal/skillfetch/list.go` (new) | `ParseListAddress`, `ReadList`, `IsRefusedAddress` |
| `internal/ref/ref.go` | `ParseListEntry` |
| `internal/skillfetch/fetch.go` | `wellKnown` accepts a path source |
| `internal/store/store_lists.go` | `ListDetail.Installable`, `AddRefsToShelf`, `ShelfHas`, `ListIDBySlug` |
| `web/src/lib/install.ts` | `listInstall` |
| `web/src/lib/ListImport.svelte` (new) | the Lists page control and preview |

---

### Task 1: The list address serves an agent-skills index

**Files:**
- Create: `internal/api/list_index.go`, `internal/api/list_index_test.go`
- Modify: `internal/store/store_lists.go` (add `Installable int \`json:"installable"\`` to `ListDetail`, line 53), `internal/api/lists.go` (`writeListDetail` line 41 and `publicList` line 451 set it), `internal/api/api.go` (routes by line 421; `openAuthPath` line 548), `internal/api/hosted.go` (`WithHostedPages`; move the body of `hostedFile` after `publicHosted` into `serveHostedFile`)

**Interfaces:**
- Produces:
  ```go
  type listIndexEntry struct{ Name, Description string; Files []string; Skill store.HostedSkill }
  func (s *server) ownHost(r *http.Request, host string) bool
  func (s *server) listIndexEntries(r *http.Request, skills []store.ListSkill) ([]listIndexEntry, error)
  func serveHostedFile(w http.ResponseWriter, r *http.Request, sk store.HostedSkill, name string)
  ```
  Routes: `GET /l/{slug}/.well-known/agent-skills/index.json` (`listIndex`) and `GET /l/{slug}/.well-known/agent-skills/{name}/{file...}` (`listIndexFile`).

- [ ] **Step 1: Write the failing tests** in `list_index_test.go`, set up as `hosted_test.go` does (a published hosted skill, a public or link list holding it):
  - `TestListIndexServesPublishedHostedSkills`: signed-out GET of the index is 200; `skills[0]` has `name`, a non-empty `description` and `files` containing `SKILL.md`; there is no `$schema`; the entry equals the one `hostedIndex` writes for that skill.
  - `TestListIndexLeavesOutWhatItCannotServe`: one list of five skills, each absent from the index: unpublished; stored host other than the request host; hosted on another reet; empty description; a second skill with an earlier entry's name. A sixth, valid skill is present.
  - `TestListIndexIsGatedLikeThePublicList`: personal, private and team lists answer 404; a `link` list answers 404 while `linkListsEnabled` is off; a list with no entry answers 404; every answer has `Cache-Control: no-store`.
  - `TestListIndexFile`: a listed file is 200 and equals what `hostedFile` serves; a file of an unlisted skill, and `../x`, are 404.
  - `TestListInstallableMatchesIndex`: the public list JSON `installable` equals the entry count; a personal list's is 0.
- [ ] **Step 2: Run** `go test ./internal/api -run 'TestListIndex|TestListInstallable' -count=1`. Expected: FAIL (404s, no `installable`).
- [ ] **Step 3: Implement.**
  - `listIndexEntries` keeps a skill when `SourceType == "hosted"`, `Cut(Source, "/")` gives a host for which `ownHost` is true, `PublishedHostedSkill(user, Slug)` succeeds (`store.ErrNotFound` skips it, any other error is returned), the name passes `store.ValidHostedName`, the description is non-empty, and the files include `SKILL.md`. The first of two equal names wins. Files are `SKILL.md` plus the sorted `Files` keys, as `hostedIndex` builds them.
  - `ownHost` is `strings.EqualFold` against `r.Host` and against the host of `s.publicOrigin()`.
  - The two handlers read the list as `publicList` does (same visibility rule, `linkListsEnabled`, `no-store`) and answer 404 for no entries. `listIndexFile` finds the entry by `name` and calls `serveHostedFile`.
  - `writeListDetail` and `publicList` set `Installable` to the entry count when the visibility is `public` or `link`.
  - Register both routes beside `publicList`; add the two paths to `openAuthPath` (a `/l/` path containing `/.well-known/agent-skills/`); in `WithHostedPages`, send that same path shape to `api` before the `webroute.Page` check.
- [ ] **Step 4: Run** the same command plus `go test ./internal/api -run 'Hosted|PublicList' -count=1`. Expected: PASS, existing hosted tests unchanged.
- [ ] **Step 5: Commit** `Serve a list's published skills as an agent-skills index`.

---

### Task 2: The list pages show the one-command install

**Files:**
- Modify: `web/src/lib/install.ts`, `web/src/lib/api.ts` (`ListDetail` gets `installable?: number`), `web/src/lib/PublicList.svelte` (commands at line 22), `web/src/lib/ListView.svelte` (address `link` at line 49)
- Test: create `web/src/lib/listInstall.test.mjs` (transpile style of `lists.test.mjs`); extend `web/tests/lists.e2e.mjs`

**Interfaces:**
- Consumes: `ListDetail.installable` from Task 1.
- Produces: `export function listInstall(address: string, installable: number, total: number): { pick: string; every: string; summary: string } | null`.

- [ ] **Step 1: Write the failing unit test**: `null` when `installable` is 0 or the address holds a space, quote, backtick, `$` or backslash; for `('https://x.example/l/a-1', 3, 5)`: `pick` is `` `npx skills@1.7.4 add https://x.example/l/a-1` ``, `every` is `pick + " --skill '*'"`, `summary` is `3 of 5 install with one command`; for `(.., 4, 4)` the summary is `All 4 install with one command`; no result contains `--all`.
- [ ] **Step 2: Run** `cd web && npm ci && node --test src/lib/listInstall.test.mjs`. Expected: FAIL (`listInstall` not exported).
- [ ] **Step 3: Implement `listInstall`** in `install.ts` using `SKILLS_CLI`. In both pages, when it returns a value, show `summary`, then `pick` and `every` each with a `CopyButton`, above the per-skill commands (which stay). In `ListView` only for a `public` or `link` list with `linkEnabled`; in `PublicList` the address is `${location.origin}/l/${slug}`.
- [ ] **Step 4: Run** the unit test (PASS), then `npm run check`, then build and run `tests/lists.e2e.mjs` with a new case: a public list with two installable skills out of three shows the summary and both commands; a list with none shows neither.
- [ ] **Step 5: Commit** `Show how to install a whole list from its address`.

---

### Task 3: A skill hosted on another reet can be fetched

**Files:**
- Modify: `internal/ref/ref.go`, `internal/skillfetch/fetch.go` (`wellKnown`, line 445)
- Test: `internal/ref/ref_test.go`, `internal/skillfetch/fetch_test.go` (fake server near line 254)

**Interfaces:**
- Produces: `func ParseListEntry(raw string) (Ref, error)` in `ref`. It tries `Parse` first. If that fails, an `https` URL with no userinfo, query or fragment, a host containing a `.` other than `github.com`, and exactly two path segments matching `commandPart`, becomes `Ref{ID: host/user/slug/slug, Source: host/user/slug, Slug: slug, SourceType: "well-known", URL: "https://host/user/slug"}`. Anything else is an error. (The id's first part contains a `.`, which a GitHub owner never does, so it cannot collide with `owner/repo/skill`.)

- [ ] **Step 1: Write the failing tests.** `ref`: `TestParseListEntry` covers a skills page URL (same result as `Parse`), `https://skills.example.org/mia/checkout-flow` (the Ref above), and errors for `http://…`, `https://github.com/a/b`, three segments, userinfo, a query. `skillfetch`: `TestWellKnownFetchesFromAPathSource` serves `/user/demo/.well-known/agent-skills/index.json` and its files on the fake server and expects `SKILL.md` back for `Ref{Source: host+"/user/demo", Slug: "demo", SourceType: "well-known"}`; `TestWellKnownPathSourceRefusesUnsafeSegments` (`..`, `@`, an empty segment) is `ErrNotFound`.
- [ ] **Step 2: Run** `go test ./internal/ref ./internal/skillfetch -run 'ParseListEntry|PathSource' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** In `wellKnown`, replace the `strings.ContainsAny(r.Source, "/\\?#@ ")` refusal with: split on `/`, the host part must not contain `\?#@ ` and be non-empty, every later part must pass `safeSegment`; the root stays `"https://" + r.Source + "/.well-known/agent-skills/"`. Nothing else in the fetch changes.
- [ ] **Step 4: Run** the new tests plus `go test ./internal/ref ./internal/skillfetch ./internal/meta ./internal/scan -count=1`. Expected: PASS (the existing redirect and private-address tests apply unchanged).
- [ ] **Step 5: Commit** `Fetch a skill hosted on another reet as a well-known source with a path`.

---

### Task 4: Read a list from another reet's address

**Files:**
- Create: `internal/skillfetch/list.go`, `internal/skillfetch/list_test.go`

**Interfaces:**
- Consumes: `ref.ParseListEntry` (Task 3); `Fetcher.readAll` and `Fetcher.start` in `fetch.go`.
- Produces:
  ```go
  const MaxListSkills = 200
  var ErrListTooLarge = errors.New("list has more than 200 skills")
  type ListAddress struct{ Host, Slug string }
  func ParseListAddress(raw string) (ListAddress, error)
  type List struct{ Name, Description, Origin string; Skills []ref.Ref; Rejected []string }
  func (f Fetcher) ReadList(ctx context.Context, a ListAddress) (List, error)
  func IsRefusedAddress(err error) bool
  ```

- [ ] **Step 1: Write the failing tests.** `TestParseListAddress`: accepts `https://Host.Example/l/design-ui-picks-4f2a9c1e/` (host lower-cased, trailing slash dropped) and the `/api/v2/public/lists/<slug>` form; refuses `http://`, userinfo, a query, a fragment, any other path, a slug that is not `^[a-z0-9]+(-[a-z0-9]+)*$` or is over 64 characters. `TestReadListRebuildsRefsFromURLs`: the server's skills carry a lying `id` and `sourceType`, and the refs come from the `url`s. `TestReadListReportsWhatDoesNotParse` (`Rejected` holds its name, the rest still returned). `TestReadListTooManySkills` (201 gives `ErrListTooLarge`), `TestReadListOverTheCap` (over 1 MiB gives `ErrTooLarge`), `TestReadListNotJSON`, and `TestReadListRefusedAddress` (a private address satisfies `IsRefusedAddress`, as in `unreachable_test.go`).
- [ ] **Step 2: Run** `go test ./internal/skillfetch -run 'ListAddress|ReadList' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** `ReadList` runs under `f.start`, reads `https://host/api/v2/public/lists/<slug>` with `readAll(ctx, url, 1<<20)`, decodes only `name`, `description` and `skills[].{name,url}`, cuts name and description to 80 and 240 characters, and counts every entry (parsed or rejected) against `MaxListSkills`. `Origin` is the host. `IsRefusedAddress` is `errors.Is(err, errAddress)`.
- [ ] **Step 4: Run** the same command plus `go test ./internal/skillfetch -count=1`. Expected: PASS.
- [ ] **Step 5: Commit** `Read a list from another reet's public address`.

---

### Task 5: Preview and add a list from an address

**Files:**
- Create: `internal/api/list_import.go`, `internal/api/list_import_test.go`
- Modify: `internal/store/store_lists.go` (`AddListToShelf`, line 599), `internal/api/api.go` (two routes), `internal/api/skill_copies.go` (optional interface beside `skillManyFetcher`, line 117)

**Interfaces:**
- Consumes: `skillfetch.ParseListAddress`, `ReadList`, `MaxListSkills`, `IsRefusedAddress` (Task 4); `ref.ParseListEntry` (Task 3); `s.ownHost` (Task 1).
- Produces:
  ```go
  // store
  func (s *Store) AddRefsToShelf(userID int64, items []ref.Ref, status string) (added, skipped int, err error)
  func (s *Store) ShelfHas(userID int64, ids []string) (map[string]bool, error)
  func (s *Store) ListIDBySlug(slug string) (int64, error)   // store.ErrNotFound when none
  // api
  type skillListReader interface{ ReadList(context.Context, skillfetch.ListAddress) (skillfetch.List, error) }
  func listImportHash(refs []ref.Ref) string   // hex sha256 of the ids joined by "\n", in list order
  func importKind(r ref.Ref) string            // "GitHub", "another reet" (a path source) or "web index"
  ```
  `POST /api/v2/lists/import/preview {address}` answers `{name, description, origin, skills:[{name, kind, source, onShelf}], rejected, newCount, hash}`. `POST /api/v2/lists/import {address, status, hash}` answers `{added, skipped}`, or 409 `This list changed. Review it again.` when the hash differs. Both are `requireWriter`.

- [ ] **Step 1: Write the failing tests** with a stub fetcher that implements `skillListReader`: preview then add puts the new skills on the shelf as `active` and as `archived`; a changed list is 409 and adds nothing; the same list twice previews `newCount: 0` and adds `0`; a skill whose name the library already has is counted in `skipped`; a viewer is refused; an address on this instance's own host reads locally with no call to the stub, for a list the person can read; the same for a list they cannot read answers `could not read that list` and never its name; a refused address answers with the fetch's own sentence; 201 skills is refused at the preview. `AddListToShelf`'s existing tests stay as they are.
- [ ] **Step 2: Run** `go test ./internal/api ./internal/store -run 'ListImport|AddListToShelf' -count=1`. Expected: FAIL.
- [ ] **Step 3: Implement.** Lift the loop in `AddListToShelf` into `AddRefsToShelf` and have `AddListToShelf` call it; `skipped` counts the `ErrSkillNameTaken` cases. The handler reads the list with a helper `readImportList(r *http.Request, address string) (skillfetch.List, error)`: an own-host address goes `ListIDBySlug` then `ListDetailFor(uid, role, id)` and builds a `skillfetch.List` from it (each skill's `URL` through `ref.ParseListEntry`, `Origin` the host), so the access rule is the person's own; any other address uses the server's `skillListReader` (an error when the fetcher is not one). The hash is `listImportHash` of `List.Skills`; `onShelf` and `newCount` come from `ShelfHas` on their ids. The add recomputes it from a fresh read, compares, then calls `AddRefsToShelf` and `s.kickSkillCopies(uid)`, and records an event as `addListToShelf` does. Errors are `could not read that list` except a refused address.
- [ ] **Step 4: Run** the same command plus `go vet ./internal/...`. Expected: PASS.
- [ ] **Step 5: Commit** `Add a list from another reet's address after a preview`.

---

### Task 6: The Lists page can add a list from an address

**Files:**
- Create: `web/src/lib/ListImport.svelte`
- Modify: `web/src/lib/api.ts`, `web/src/lib/SharedLists.svelte` (beside "Create a list", line 91)
- Test: `web/tests/lists.e2e.mjs`

**Interfaces:**
- Consumes: the two endpoints of Task 5; `AddStatusDialog.svelte` and `addStatus.ts`.
- Produces in `api.ts`:
  ```ts
  export interface ListImportPreview { name: string; description: string; origin: string; skills: { name: string; kind: 'GitHub' | 'another reet' | 'web index'; source: string; onShelf: boolean }[]; rejected: string[]; newCount: number; hash: string }
  export async function previewListImport(address: string): Promise<ListImportPreview>
  export async function importList(address: string, status: 'active' | 'archived', hash: string): Promise<{ added: number; skipped: number }>
  ```

- [ ] **Step 1: Write the failing browser case** in `lists.e2e.mjs` (the file's own mocking style): the control shows only for a writer; pasting an address and choosing Preview shows the list name, its origin, the skill rows with their kind, and "7 skills · 5 new · 2 already in your library"; Archived plus confirm calls `importList` with `archived` and the preview's `hash`, then shows `Added 5 skills.` and, when `skipped` is 1, `Left 1 alone: your library already has a skill of that name.`; a failed preview shows its sentence under the field.
- [ ] **Step 2: Build and run** `tests/lists.e2e.mjs` as the constraints describe. Expected: FAIL (no control).
- [ ] **Step 3: Implement** `ListImport.svelte` (label "Add a list from an address", button "Preview", the preview as in the spec's sketch, then `AddStatusDialog` for Active or Archived with the machine count as Add all does) and mount it in `SharedLists.svelte` for writers. Add the two functions to `api.ts` through the existing `req`.
- [ ] **Step 4: Run** the suite again (PASS), then `npm run check`, and look at the control and preview in light and dark at 390 px and desktop.
- [ ] **Step 5: Commit** `Let the Lists page add a list from another reet's address`.

---

### Task 7: Documents, notes and the full checks

**Files:**
- Modify: `docs/sharing.md` ("Publishing and revoking publication" and "API additions")
- Create: `changelog.d/list-install.md`, `docs/handoffs/log/LIST-INSTALL-2.md`

- [ ] **Step 1: Write the docs.** `sharing.md` says a published list's address installs with the CLI (only published skills hosted here, the rest keep their own commands), how to add a list from another reet's address, that only public addresses are reached, that one import is at most 200 skills, and lists the two index routes and the two import endpoints. The changelog fragment is one bullet with a bold lead, written for the person running reet. The handoff entry says what was built, what was checked and what was not (no run against the real CLI unless Step 2 does it).
- [ ] **Step 2: Check against the real CLI.** In a scratch directory, `npm pack skills@1.7.4`, start the built server with a public list holding one published hosted skill, and confirm `node <pkg>/bin/cli.mjs add <address> --skill '*'` lists and installs it into a scratch home. Record the result in the handoff entry either way.
- [ ] **Step 3: Run everything:** `go vet ./...`, `go test -race ./...`, `cd web && npm ci && npm run check`, and, because `installable` joins the list JSON the MCP returns, `go build -o /dev/null ./mcp/test/fixture` then `cd mcp && npm ci && npm test`.
- [ ] **Step 4: Commit** `Document installing a list from its address`.
