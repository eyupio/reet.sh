# Contributing to reet.sh

Thanks for wanting to help. reet.sh is a small, self-hosted tool, and the aim is to keep it that way: one Go binary, one SQLite file, an embedded Svelte UI, no external services.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md). Your contributions are licensed under the project's [AGPL-3.0](LICENSE) licence.

## Ways to help

- **Report a bug.** Use the bug template. Include your version (`/api/version`, or the Admin page), how you run it, and the steps to reproduce.
- **Suggest a feature.** Open an issue first and describe the problem you are trying to solve. A short discussion before code saves everyone time.
- **Fix something.** Issues labelled `good first issue` are a gentle start.
- **Improve the docs.** Typos, unclear steps and missing examples all count.
- **Security problems** do not go in public issues. See [SECURITY.md](SECURITY.md).

## Development setup

You need Go 1.27.1 or newer and Node 22. The private-connection tests use a local
Tailcat relay and need loopback sockets and network-interface discovery; they do
not contact hosted relays or require root or a TUN device.

```sh
git clone https://github.com/eyupio/reet.sh && cd reet.sh
cd web && npm ci && npm run build && cd ..   # builds the UI into web/dist, which the binary embeds
go run ./cmd/reet serve                       # http://localhost:8080
```

For UI work run `npm run dev` in `web/`; it proxies the API to `localhost:8080`.

To try it without sign-in on your own machine: `REET_AUTH=none REET_DATA_DIR=/tmp/reet go run ./cmd/reet serve`.

## Before you open a pull request

Run what CI runs for the files you changed:

```sh
cd web && npm ci && npm run check && cd ..
cd mcp && npm ci && cd ..
go build -o /dev/null ./mcp/test/fixture
cd mcp && npm test && cd ..
go vet ./...
go test -race ./...
```

`image.yml` runs these only when a pull request touches `cmd/`, `internal/`, `web/`, `mcp/`, `scripts/` or the Go module
files, so a documentation-only pull request skips the Go run, and of the Go packages it tests only those that the change can
affect (`scripts/ci-affected.py`); a push to `main` tests them all. For docs changes, run the build and browser checks in
[Documentation website](#documentation-website) below; for UI changes, see the browser suites in
[docs/ui-verification.md](docs/ui-verification.md).

Then check that:

- The change does one thing. Unrelated clean-ups belong in their own pull request.
- New behaviour comes with a test, and the test fails without your change.
- User-visible changes update the README (settings table, commands, screenshots) in the same pull request.
- No new dependency is added without a reason in the description. The binary stays small on purpose.
- The UI still works in light and dark mode and at phone width.
- Do not edit `CHANGELOG.md` or `handoff.md`. Follow the two-file rule in [AGENTS.md](AGENTS.md): a handoff entry in
  `docs/handoffs/log/` for every change, and a changelog fragment in `changelog.d/` for anything a person running reet
  would notice.

CI performance comparisons compile both revisions first, skip a package whose
binary is the same on both sides, then interleave eight
one-second samples with the starting revision reversed on alternate rounds. To
run the same comparison locally, use `bash scripts/bench-compare.sh BASE_DIR
PR_DIR OUTPUT_DIR`, with `benchstat` on PATH for
`python3 scripts/bench-gate.py OUTPUT_DIR/base.txt OUTPUT_DIR/new.txt 15`.
`BENCH_REGEX` can select a smaller benchmark set; CI retains its existing set
and statistically significant 15% regression gate. Every sample runs with two
processors (`BENCH_CPU`), because a processor count that changes between
samples gives one benchmark two names and benchstat then compares fewer samples
than were taken. A regression has to be seen twice: CI measures again only what
the first comparison put over the gate (`--failed-to FILE` names it), and fails
on that second comparison.

## Gaffer offline acceptance

After building `web/dist`, run `bash scripts/test-gaffer-offline.sh native`,
`docker` or `all`. This starts an isolated test controller with synthetic account
credentials, a local fake provider and a fake worker over the real authenticated
private WebSocket. Playwright uses real HTTP and the production browser bundle;
it does not intercept API requests or use configured providers. The runner needs
Go, Node/web dependencies, Chromium and (for Docker) a Linux Docker daemon.
`PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` selects the browser; `REET_UI_SCREENSHOTS`
selects the capture directory.

The Docker gate compiles the API test harness for the production Dockerfile's
runtime base and non-root user, with a read-only filesystem and temporary data.
It validates that runtime environment, rather than production CLI packaging or
service installation. Controller restart closes and reopens the database and
reloads the sealed test key. Test control routes are compiled only into the test
binary. Temporary processes, containers and the fixture image are cleaned up.
See [the acceptance contract](docs/handoffs/gaffer-offline-acceptance.md).

## Manual agent probes

The `scripts/probe-*.py` scripts and `scripts/check-claude-credentials.py` start real agent CLIs against isolated homes
and stubs; they install nothing and most make no model call. [docs/device-checks.md](docs/device-checks.md) has the
commands and expected results. `scripts/check-claude-credentials.py prompt` makes a real, billable model call and refuses
to run without `--yes-spend`.

## Style

- **Go:** `gofmt`, small packages under `internal/`, errors returned rather than logged and ignored. Comments say why, not what.
- **Svelte/TypeScript:** follow the surrounding code; keep components small and the UI accessible (labels, focus order, reduced motion).
- **Prose:** British spelling, plain words, no marketing.
- **Commits:** imperative, plain sentence, no prefix ("Add tag merge to the admin page"). Keep each commit buildable.

## Pull request flow

1. Fork, then branch from `main`.
2. Make your change, with tests.
3. Open a pull request using the template. Say what changed and why, and how you checked it.
4. CI runs the web and MCP checks and the Go tests that your change can affect (in seven shards). A maintainer reviews; expect questions, not just approval.
5. Pull requests are squashed or merged by a maintainer once green and approved.

### Staged work

Larger changes move through the same stages: plan, code, review, test, pull request, babysit CI, merge. Write the plan
down before changing code, review the diff before opening the pull request, and keep the pull request green through
review. A maintainer merges once green and approved.

## Brand assets

The logo and colours live in [`brand/`](brand/README.md). Please follow its usage notes if you use the marks, and do not present a fork as the official project.

## Questions

Open a discussion or an issue. There are no silly questions, only undocumented behaviour.

## Documentation website

The showcase, documentation and field guide are one MkDocs site. Install the pinned documentation dependencies in a virtual environment, then build and check it:

```sh
python -m venv .venv-docs
.venv-docs/bin/pip install -r docs/requirements.txt
.venv-docs/bin/mkdocs build --strict
.venv-docs/bin/python scripts/check-docs.py
```

For the browser smoke tests, install `scripts/requirements-docs-browser.txt` in that environment, run `python -m playwright install chromium`, and then `python scripts/check-docs-browser.py`. These checks use only the generated static site; they do not start the application or a coding agent. CI runs both checks before publishing.

Use `mkdocs serve` from that environment for a local preview. `DOCS_SITE_URL` sets the canonical origin, including a subpath when needed; `DOCS_NOINDEX=true` marks a private preview as non-indexable.

- Edit the homepage in `docs/index.md`. Its rendered content is also indexed by the documentation search.
- Add guide Markdown to the Guides navigation and `extra.field_guides` in `mkdocs.yml`. Use an existing guide’s front matter for its category, card, hero and related pages. Reading time is calculated from the source.
- `overrides/` contains the shared header, footer, article and hub templates. The custom styles and script live in `docs/assets/`; fonts and their licence are served locally.
- Keep old page paths stable when reorganising navigation. The rendered-site check verifies raw HTML/template links as well as Markdown links, heading anchors, social assets, structured data, search coverage and crawler files.
- Each built-in skill's page on the docs site shares its own card. After adding a built-in skill or changing its description, run `node scripts/capture-skill-cards.mjs` (after `npm --prefix web ci`) to render `docs/assets/og/skills/<name>.png` and the `/skills/` card; `--only=<name>,index` renders just those. `hooks/docs_test.py` fails while a built-in skill has no card.
- To refresh the landing-page product images, install the web dependencies and run `node scripts/capture-docs-workspace.mjs`. It captures the real application with synthetic API data in desktop and phone layouts, in both themes, and checks the light-mode Gaffer portrait surround. Images and their sizes and SHA-256 digests are recorded in `docs/images/workspace/manifest.json`; the capture updates references in the landing page, session-board guide and README together. The Desks picture comes from `scripts/capture-docs-desks.mjs` and the Factory picture from the Factory page's browser test; `--only=desks,factory` (any of `workspace`, `gaffer`, `desks`, `factory`) refreshes just those and leaves the other entries as they are. Historical UI-verification captures keep their original filenames.
- The share image is `docs/assets/brand/social.png`; its source is `brand/docs-social.html`. Render it at 1200 × 630 with the local brand assets and fonts when updating it.

The existing docs workflow publishes GitHub Pages after a successful main-branch build. Design notes, research and handoff directories remain excluded from publication.
