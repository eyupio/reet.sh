## WEB-UI-AUDIT-1: Add a built-in web UI audit skill (27 December 2026)

`reet-web-ui-audit` covers first visits, repeat work and recovery across page families and device sizes.
It pairs checks for noisy alerts with checks for missed failures. It reports evidence and proposed fixes by
default. The Factory contract lists the skill and the README gives a sample request.

Checked the built-in front matter, Factory list and entry length tests and the changelog collector dry run.
A temporary HTTP test downloaded the embedded SKILL.md through the discovery endpoint and matched its contents.
The change adds review instructions only. No live product audit or full test suite was run.
Rendered the sharing card with scripts/capture-skill-cards.mjs and checked all 52 docs hook tests.
