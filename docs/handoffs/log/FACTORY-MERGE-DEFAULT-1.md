## FACTORY-MERGE-DEFAULT-1: the planned account-level Factory merge default is documented (28 November 2026)

Docs only.

**What changed.** `docs/factory.md` gains a "Not yet available" note in **Merging** describing the planned move of the
account default from **Let new pipelines merge by themselves** in Gaffer settings to **Factory settings**, with two
values, **Wait for approval** and **Merge by itself**. It says each new pipeline records the default at creation, a
per-pipeline override still wins, the effective mode is shown in the UI and reported by the factory read tools, existing
accounts and pipelines keep their behaviour, and applying the default to existing pipelines is a separate confirmed
backfill that first says how many it would change. It also says changes and backfilled pipelines are audit-logged, and
that an MCP or API connection can read the default but cannot make it more permissive without a separate permission
granted in the UI. `docs/gaffer-ai.md` gains the same planned-change lead-in in **YOLO and merging by itself** and links
to `factory.md#merging`. Both pages add the sentence that, with approvals on YOLO, merging by itself removes the last
human gate before code lands.

**Why.** The brief asks for the account default to be documented on the Factory page and the merge/approvals explainer.
The behaviour is not shipped, so the note is marked **Not yet available** and keeps the current rule that added and
MCP-started pipelines always stop at Ready to merge, rather than promising a scope that is still undecided.

**Checked.**

- `python3 scripts/check-docs.py`: 77 pages; local links, anchors, assets, metadata, schema, search, sitemap and
  crawler files pass.
- `mkdocs build --strict` in the repo's pinned environment (`docs/requirements.txt`: mkdocs 1.6.1, mkdocs-material 9.8.0,
  pymdown-extensions 12.3). The build succeeds; the only output is the usual page-not-in-nav notices.
- `factory.md#merging` resolves from `gaffer-ai.md`.
- Read the changed text against the existing statements on merging (`docs/factory.md` Merging), YOLO approvals, and the
  MCP rules (`mcp_tools.json`, `factory-contract/mcp.md`) and `GafferSettings.svelte` so the planned note does not
  contradict shipped behaviour.

**Not checked.** No live UI or controller run: the setting does not exist yet. No e2e test or browser check was made.

**Known limits.** The note deliberately leaves the decision on whether the future default applies to added and
MCP-started pipelines open; it preserves today's "always stop" rule until the product decision is made. The migration
for accounts already on the Gaffer auto-merge default is described at a high level only.
