## AGENT-USAGE-PRIOR-ART-1: a research note on how other tools obtain and present coding-agent usage (28 November 2026)

A desk-research note, `docs/research/agent-usage-prior-art.md`, written to map the art of the possible before reet
supports more agents. It baselines reet at `4663570e`, surveys prior art in three groups (local usage tools and
dashboards, observability stacks and gateways, and the agents and provider consoles themselves), compares them in one
table, and lists presentation patterns worth copying plus the gaps. It changes no application code, schema or UI, and
copies no code from another project.

What changed. The note itself, added in `a4dfc954`. `bac2c6ca` corrects two repository links that had moved owner and
checks the pinned commits still resolve. `docs/research/` stays in `exclude_docs` (`mkdocs.yml:97-103`), so the page is
not published.

Checked. `mkdocs build --strict` passes (MkDocs 1.6.1, Material 9.8.0, the versions pinned in `docs/requirements.txt`);
`python3 scripts/check-docs.py` passes (77 pages); `git diff --check` is clean. Every reet path cited was checked
against `4663570e`. Every external repository path was read at the commit or tag recorded beside it, and URLs were
checked for resolution on 28 November 2026. No project was installed, built or run.

Not checked. Provider-console pages have no commit or tag, so their claims are marked unverified. Profiles of the
externally surveyed projects were spot-checked for existence rather than every line being re-read. Licence analysis
covers whether a licence is OSI-approved, not compatibility with reet's distribution.

Open decision. The note names the projects it compares, which conflicts with the house style in `AGENTS.md:16` against
naming compared products in docs. The review escalated this instead of stripping the survey, since a comparison
without names would be much less useful; a maintainer should decide before merge.
