## SKILLS-RACK-1: Community, shared lists and published skills share one ribbon look (2026-12-03)

The owner asked for the public skill surfaces to be redesigned as a directory, in reet's own look, and picked the
"Ribbon rack" direction from three mocks. They chose to widen the published page's policy to its own fonts, styles and
one script, and to ship the app first and the docs site's built-in skill pages next.

**What changed**

- `Community()` (`internal/store/store_groups.go`) counts how many public lists hold each skill (`ListSkill.ListCount`,
  only set there). An instance with no install counts still has an honest order.
- `web/src/lib/Community.svelte` keeps its page header (the h1 is still "Community", as `supporting-nav.e2e.mjs`
  needs) and puts a rack under it: up to 14 ribbons hung from a rail, longest for the most installs,
  installs this week or public lists (`rackMeasures`, `rankSkills`, `ribbonLength` and friends in `community.ts`). The
  first gets the accent and the rose. "Hang by" only shows when more than one measure has data. A ribbon for a skill
  published here opens its page; any other jumps to its row in the list below, which now shows its rank and figure.
- `ribbonSway.ts` swings the ribbons as a damped spring when a mouse brushes past, and once when the rack appears or its
  order changes. Touch and reduced motion get none of it.
- `web/src/lib/PublicList.svelte` shows each skill as a ribbon off a page edge; the ribbon's reach follows its installs
  when any have them. The list note is a labelled card instead of a border stripe. Hosted skills link to their page.
- The published skill page (`hostedPage` in `internal/api/hosted.go`) is rebuilt on `web/public/skill-page.css` and
  `skill-page.js`: an accent spine (a band on phones), the install command and the prompt as two tabs with Copy, and
  the SKILL.md text. Without JS both ways show and the copy buttons stay hidden. The CSP is now `'self'` for styles,
  fonts and scripts and still allows nothing inline; the skill's own text is never rendered.
- Clicking a hosted ribbon morphs it into that page's spine with a cross-document view transition
  (`view-transition-name: skill-ribbon`) where the browser supports one.
- `skill-page.css` repeats the app's colour tokens; a test in `theme.test.mjs` fails if they drift from `app.css`.

**Left as it was**

- The docs site's built-in skill pages (`hooks/docs.py`) are the next pull request.
- The rack shows at most 14 ribbons; the full list below it is unchanged, so the Community browser suite still holds.
