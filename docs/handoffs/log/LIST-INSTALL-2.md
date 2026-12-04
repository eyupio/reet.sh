## LIST-INSTALL-2: A list's address installs with the skills CLI, and a list from another reet can be added from its address (2026-12-04)

Built to the design in LIST-INSTALL-1 (`docs/superpowers/specs/2026-12-04-install-a-list-from-its-address-design.md`).

**What was built**

- **The address is an index.** A public list, or a link list while link lists are on, serves
  `GET /l/{slug}/.well-known/agent-skills/index.json` and `.../{name}/{file...}` (`internal/api/list_index.go`). One
  function, `listIndexEntries`, decides what is in it, and the same function gives the list JSON its new `installable`
  count, so the page and the index cannot disagree. Only skills whose source type is `hosted`, whose stored host is this
  reet's own and whose page is still published are served, one entry per name (the first wins), at most 200 list skills
  examined. A skill with no description or an invalid name is left out, because the CLI throws away a whole index for one
  bad entry. Nothing to offer is a 404, not an empty index. No third-party file is re-hosted.
- **The list pages show the command.** `PublicList.svelte` and `ListView.svelte` (through `ListInstall.svelte`) show
  `npx skills@1.7.4 add <address>` and `... --skill '*'`, and "N of M install with one command". Never `--all`, which in
  the pinned CLI also means every agent with no questions.
- **A skill hosted on another reet is fetchable.** `ref.ParseListEntry` reads `https://host/user/slug` as a well-known
  source with a path (id `host/user/slug/slug`), and `skillfetch.wellKnown` accepts such a source. Those skills are left
  out of the skills.sh metadata refresh, which has no page for them.
- **Another reet's list can be read.** `skillfetch.ReadList` reads `https://host/api/v2/public/lists/<slug>` through the
  guarded fetcher (https, public addresses, same-host redirects, 1 MiB cap). A list of more than 200 skills is refused, not
  cut short. Each skill's ref is rebuilt from its `url` alone; the other server's `id`, source type and name are ignored,
  because `upsertForRevive` is first-writer-wins on `skills.id` and a lying list could otherwise poison a catalogue row.
- **Preview, then add.** `POST /api/v2/lists/import/preview {address}` and `POST /api/v2/lists/import {address, status,
  hash}` (`internal/api/list_import.go`, writers only). The preview carries a hash of the ordered ids it showed; the add
  reads the list again and answers 409 "This list changed. Review it again." if the hash differs. An address on this
  reet's own host is read locally by slug with the person's own access and no request; a skill of this reet in such a list
  must be published here, as add by link requires, or it is listed as one that cannot be added. Errors are the constant
  "could not read that list", except three cases worded by reet itself: an address that is not a list's (its own 400
  sentence, "expected the https address of a list, such as https://host/l/design-ui-picks, with no password, query or
  fragment", from `skillfetch.ParseListAddress`), a refused address and an over-200 list.
- **Which host is this reet's own, and the default port.** `ownHost` (`internal/api/list_index.go`) is the host of the
  public address when there is one and the host of the request when there is not, never both, as the spec says and as
  `hostedRef` names a row: a `Host` header a caller chose cannot make rows stored under an old alias count as this
  reet's. The index, its count, its file route and the import (the address check and `ownRef`) all use it. `https://host`
  and `https://host:443` are one address: `ref` (`reetSkill`) and `skillfetch.ParseListAddress` drop a literal `:443`
  (any other port is kept), so a skill named both ways is one catalogue row and the preview's origin shows no `:443`.
- **The Lists page control.** `/shared` has **Add a list from an address** (`web/src/lib/ListImport.svelte`): address,
  Preview, the skills with where each comes from, then the same Active or Archived choice Add all asks.
- `docs/sharing.md` says all of this, and lists the two index routes and the two import endpoints.

**Checked**

- **Against the real CLI.** `skills@1.7.4` (`npm pack`, unpacked in a scratch directory; its two declared runtime
  dependencies, `yaml` and `tar`, installed beside the package, not in it). A scratch `reet` binary
  (`REET_AUTH=none`, a scratch data directory, `REET_ADDR=127.0.0.1:18791`) with a public list holding one published
  hosted skill (`reet-list-check`, a `SKILL.md` and `notes.txt`; the `reet-` name is the account's default prefix). The CLI
  was run from a scratch directory, with `HOME` an empty scratch directory, `DISABLE_TELEMETRY=1`, `DO_NOT_TRACK=1` and
  `NO_PROXY=127.0.0.1,localhost`, over plain `http` (the CLI accepts it for a loopback address):
  - `node <pkg>/bin/cli.mjs add http://127.0.0.1:18791/l/cli-check-list-3df92bda --list` answered "Found 1 skill",
    `reet-list-check`, its description and "Files: SKILL.md, notes.txt", exit 0.
  - `... add <same address> --skill '*' --agent claude-code -y` answered "Installed 1 skill" and "reet-list-check
    (copied) -> ./.claude/skills/reet-list-check", exit 0. `SKILL.md` and `notes.txt` were in the scratch project, byte for
    byte what was published, and `skills-lock.json` was written there. Nothing was written to the scratch home.
  - Unpublishing the skill made the index and its files answer 404 at once and `installable` 0; publishing it again
    brought both back (200).
  - Not run: the plain command's interactive prompts (a person answers them), `--all`, and any `https` address. The
    server was stopped by its PID.
- `go vet ./...`: clean.
- `go test -race ./...` (one run, 18m49s on 4 CPUs): 51 packages ok and no failed test, but three packages
  (`internal/api`, `internal/backup`, `internal/gaffer`) hit go's default 10 minute per-package timeout, and
  `internal/store` passed at 600.1 s, just inside it. Each timed-out package was only seconds into its next test, so
  nothing hung: `scripts/ci-go-shard.sh` already says `internal/api` and `internal/gaffer` take about 26 and 21 minutes
  under `-race`, which is why CI shards them with `-timeout=40m`. Those three were then run the way CI runs them, once
  each: `sh scripts/ci-go-shard.sh api-1` ok (1207.8 s), `api-2` ok (1298.0 s), `gaffer-1` ok (999.8 s), `gaffer-2` ok
  (1130.2 s), and `go test -race -timeout=30m ./internal/backup` ok (709.3 s); that `-timeout=30m` is the `rest` shard's
  own timeout in `scripts/ci-go-shard.sh` (backup is in that shard), applied to that one package, not a hand-picked
  value. The two `api` shards together run every test in the package once. The suite was not run as one unsharded
  command with a long timeout. Each of the three timed-out packages was re-run once under the timeout CI gives it, and
  no timeout was lengthened by hand.
- `cd web && npm ci && npm run check`: 144 test files passed, svelte-check 576 files, 0 errors, 0 warnings (1m42s).
- `go build -o /dev/null ./mcp/test/fixture`, then `cd mcp && npm ci && npm test`: 18 tests, 18 pass (`installable`
  joining the list JSON the MCP returns breaks none of them).
- `python3 scripts/changelog_collect.py` (without `--write`) lists `changelog.d/list-install.md` and finds no malformed
  fragment.
- The docs were read against the Go: the routes in `internal/api/api.go`, the response shapes and sentences in
  `internal/api/list_import.go` and `list_index.go`, the limits in `internal/skillfetch/list.go`.
- After the final review, one fix wave (the host rule and `:443` above, and these docs): `go test ./internal/ref
  ./internal/skillfetch -count=1` ok, `go test ./internal/api -count=1` (the whole package, no `-race`) ok in 318.8 s, and
  `go vet` and `gofmt -l` clean. Each code change has a test that failed without it.
- Earlier tasks left their own tests (`internal/api/list_index_test.go`, `list_import_test.go`, `skillfetch/list_test.go`,
  `ref_test.go`, `web/src/lib/listInstall.test.mjs`, `addStatus.test.mjs`); those ran inside the runs above.

**Not checked, and left**

- The browser suite `web/tests/lists.e2e.mjs`, which has the cases for the list page command and the Lists-page control,
  passed twice: at the end of Task 2 and at the end of Task 6 (each task report says the whole file passed). It was not
  re-run after Task 6, so not at the final head and not in the Task 7 full run (it needs a built UI and a preview server,
  and the brief's checks did not include it). No real second reet was used: the import was tested against fakes, never
  against another running reet over https.
- How a machine scan classifies a skill installed with `npx skills add <list address>`. The lock records the source's
  base URL as `/l/<slug>`, which `scan.readLock` may not map to a hosted source, so such a skill may show as unknown.
  Not examined.
- Whether the skills CLI falls back to another `.well-known` path when the list index answers 404 (the single-page app
  answers some paths with HTML and status 200). Not examined.
- A writer who sets a foreign `Host` header on an instance with no public URL can make `ownRef` make `hosted/<foreign
  host>/...` rows for skills that are published here. Add by link behaves the same; it predates this work. Left.
- No rate limit was added to the preview, the add or the anonymous index (add by link has none either).
- A skill hosted on another reet (a path source) is added with its slug as its name and a blank description, and nothing
  fills them in later: the metadata refresh skips it and the copy saves only the bundle.
- The refused-address sentence for a list reads "Couldn't get the files: ...", because it reuses the sentence add by link
  gives.
- The preview's "new" count can be more than the add adds, when a skill's name is already taken by another source in the
  library. The result sentence says how many were left alone.
- `ref.ParseAt` now accepts a bare `host/user/slug/slug` as a path-source id, so that an id kept in the library parses
  back. People can also type it into the add box, and the skills.sh topic scrape can reach it.
- No rate limit on the preview or the add (add by link has none). The index and the `installable` count make up to 200
  small lookups per request, which is the cost of one anonymous request on a list that big.
- The Lists-page control is always visible to writers, not collapsed.
- Left out on purpose: reets on a private network, saved peers, following a list and a favourites list.
