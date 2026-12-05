## HOSTED-OFFER-1: the docs home and a new reet cloud page put the hosted offer beside the free one (5 December 2026)

Why. The docs home page promoted only the free, self-hosted reet.sh. reet cloud (cloud.reet.sh) is the same instance, hosted
and kept current for you, and the site never said so. Four lines said the opposite: "There is no reet-hosted control plane
for your fleet" on two compare pages, the same claim in the field guide's side note, and a home FAQ answer that treated
reet.sh as something you only run yourself.

What changed.

- Home (`docs/index.md`, `docs/assets/stylesheets/hosted.css`, `docs/assets/javascripts/hosted.js`): the first screen is now
  two doors with equal weight, "Run it yourself" (free, the install command, a ledger of who upgrades, backs up and
  recovers) and "Have reet cloud run it" (the same ledger for the hosted side). A "Yours either way" row names what is the
  reader's on both paths. A second screen shows the Machines screenshot (labelled as example data) under "One control room,
  whoever runs it". The divider between the doors is a plain rule without script; with script it is a separator the reader
  can drag or move with the arrow keys, clamped to 38 to 62 per cent so neither headline clips.
- `docs/cloud.md` (new, `layout: hosted` through `overrides/main.html`): what reet cloud is, who looks after what, what is
  included and what stays yours, and how to leave. The diagrams are HTML and CSS, labelled "Illustration".
- A "reet cloud" entry in the header (`overrides/partials/header.html`, `mkdocs.yml`) and the footer. The tagline on every
  page (footer and mobile drawer) said "Self-hosted. Open source. Yours."; it now says "Open source. Yours to run, or let
  reet cloud run it.".
- `hooks/hosted.py` reads the price from `https://cloud.reet.sh/pricing` once per build and fails closed: it shows a figure
  only when that page states exactly one monthly per-instance price. The pages carry a `<!-- hosted-price -->` marker that
  becomes either "£X a month per instance. Read from cloud.reet.sh when this site was built." or "One flat price per
  instance, set on cloud.reet.sh." Today that page states no price, so every build shows the second form. An unreachable
  site logs at info, not warning, so an offline `mkdocs build --strict` still passes.
- The four lines that contradicted the offer now say what is published: you run reet.sh yourself, or have reet cloud run it
  for you. The home FAQ also gains "Can I leave reet cloud later?", answered from the cloud site's own words.
- `hooks/docs.py` gives `/cloud/` its own section name and marks the `hosted` layout as a `WebPage` in the page's structured
  data; `mkdocs.yml` lists the stylesheet, the script, the hook and the nav entry. `/cloud/` reaches the sitemap and
  `llms.txt` without a special case.

Checked.

- `python -m unittest discover -s hooks -p '*_test.py'`: 52 tests, including `hooks/hosted_test.py` (one price, split
  across tags, whole amounts, the same price twice, two different prices, per-seat and per-year charges, a zero price, a
  price inside a script, today's page with none, an offline or cut-off reply logging only at info, and the marker
  replaced or left out).
- `mkdocs build --strict`, `scripts/check-docs.py` (80 pages) and `scripts/check-docs-browser.py` pass. The checker caught
  two relative links on `/cloud/` that pointed under `/cloud/`; both fixed.
- The built home and `/cloud/` at 1440, 1024 and 390 wide, light and dark: no horizontal scroll, no clipped headline, and
  every text run in the new blocks at 4.5:1 or better (3:1 for large text), measured from the computed colours. The
  divider at both ends (Home and End keys) at 1440 and 1024, and the page with script off.
- The new CSS uses only the site's colour variables.

Not checked.

- The figure path against the live site: cloud.reet.sh states no price today, so only the unit tests exercise a price.
- A touch drag of the divider on a real phone; the 44 px targets on a coarse pointer are in the CSS but were only seen in
  an emulated viewport.
- The hosted page's claims are the ones cloud.reet.sh publishes as of 5 December 2026. If that site changes, this one does
  not follow, apart from the price.
