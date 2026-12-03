## ID: Synthesise the staged UX review: uniformity, use cases and overdrive (3 Dec 2026)

Docs only. No product code, test or changelog fragment changes.

**What was done.** This part compares the three area reports, settles where pages solve the same job differently,
re-walks use cases 1 to 9 across page boundaries, collects the overdrive ideas, writes the synthesis and folds the
working terms list into it. The findings from the parts are referenced by their existing ids and are not restated.

**Files.** `docs/design/ux-review/uniformity.md` (new: divergence decisions, cross-page findings UNI-01 to UNI-05,
use-case hand-offs, overdrive ideas), `docs/design/ux-review/README.md` (new: summary, top ten, vocabulary table,
index of all 35 findings, prior audits, coverage register), `docs/design/ux-review/patterns.md` (removed; its terms and
patterns now live in `uniformity.md` and the README vocabulary), the three area reports (only their `patterns.md`
references now point at the new home), and this handoff entry. This entry is the only change outside the folder.

**Method.** Read `PRODUCT.md`, `AGENTS.md` and the three reports. Built the client at `09d5954c` with `npm run build`
in `web/`, served it with `vite preview --host 127.0.0.1 --port 4831 --strictPort`, and drove it with Playwright 1.64.1
using the existing `web/tests/helpers/workspace.mjs` fixtures to check the hand-offs that cross areas. Stopped the
preview by its own PID. The page-level matrix (1440 and 390 px, light and dark, realistic, empty and failed states) is
in the three parts; this part inherits it and cites their shots.

**Findings.** 35 in total: 24 minor and 11 polish; no critical or major. The five new cross-page findings are a failed
first read with nine shapes (UNI-01), the account date format stopping at some page boundaries (UNI-02), two states
named four ways (UNI-03), recovery verbs multiplying (UNI-04) and Account and Admin using different section navigation
(UNI-05). The top ten, vocabulary and full index are in the README.

**Prior audits.** `docs/ux-review.md`, `UI_AUDIT.md`, `docs/desk-terminal-ux-audit.md` and
`docs/design/agents-home/fidelity-audit-1.md` are settled id by id in the README and the part reports. Fixed items are
not repeated; still-open items are named by their original id.

**Not checked.** No live controller, machine, provider, mail server, off-site backup destination or identity provider
was contacted: the API was stubbed, so real planning, stage sessions, mail sends, backup runs, SSO linking and a
controller move were not exercised. Use case 4's plan, delivery-review and merge internals were read from source and
the existing suites, not driven. Screen-reader output was not tested with a screen reader; accessible names were read
from the DOM. Motion and reduced motion were not reviewed beyond the static layouts. The cross-area hand-offs that are
plain links were checked in the built UI; the rest are reasoned from the part walks and source.
