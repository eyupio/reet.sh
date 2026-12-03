## SKILLS-RACK-2: The docs site's built-in skill pages hang from the same ribbon (2026-12-03)

The second half of SKILLS-RACK-1, which the owner asked to follow the app: the pages the docs build writes for the
built-in skills at `/eyupio/<slug>/` now look like a controller's published skill page.

**What changed**

- `skill_page` (`hooks/docs.py`) sets `layout: skill`, adds the publisher line, puts the install command and the
  prompt that uses the skill without installing it (`skill_use_prompt`, the same text as `hostedUsePrompt` in
  `internal/api/hosted.go`) in two tabs under "Take it down", and lists a skill's supporting files with links to
  where the skills command reads them. The skill itself is still shown in a fence, never rendered.
- `overrides/main.html` gives the `skill` layout no side bars and renders `partials/skill-page.html`: an accent spine
  with the rose and "Published by eyupio" beside the content, a band across the top on phones.
- The styles are at the end of `docs/assets/stylesheets/mkdocs.css` and use the site's own tokens, so both themes
  follow. The spine stays below the 86 px sticky header; if the header's height changes, change `top` with it.

**Left as it was**

- There is no index of the built-in skills on the docs site; the rack lives on a controller's Community page, which
  has install counts to rank by. The docs site has none.
- Copy comes from Material's code-copy button, not the controller page's own script.
