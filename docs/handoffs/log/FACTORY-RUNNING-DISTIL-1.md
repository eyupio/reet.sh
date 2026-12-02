## FACTORY-RUNNING-DISTIL-1: A running pipeline's detail is shorter and says nothing is needed (2 December 2026)

On the Factory, the detail of a pipeline that is working by itself gave most of its first screen to a long objective
and the full skill suggestions card, and never said outright that the person owed it nothing. The bar's "What do you
want to do?" then read as a request.

What changed.

- `PipelineDetail.svelte`: while the item is not waiting, the skill suggestions are `SkillBuddy`'s existing `compact`
  form (one folded line, as above the chat composer), placed under the stage's facts instead of above them. A waiting
  pipeline keeps the full card after its Waiting for you card, as before.
- The note of a working pipeline starts with **Nothing is needed from you.**, then the note as before.
- An objective longer than about 200 characters is cut at a word near 160 with Read all of it / Show less (the
  page's `expanded` record, key `objective-<outcome id>`). The eyebrow drops "· pipeline 1 of 1" for a lone pipeline.
- "the controller is starting sessions" keeps its weight but not the accent colour, which means "you".
- `Factory.svelte`: Other sessions shows its explaining line only when it lists something or the page is narrowed
  to a project or group; the empty card under it already says the same.
- `tests/skill-buddy.e2e.mjs` opens See skills before it reads the warning and reviews the skill.

Checked.

- `npm run check` (142 files, svelte-check 0 errors) and a build.
- Browser, against the built UI: `skill-buddy`, `factory-pieces`, `gaffer-factory`, `gaffer-factory-session`,
  `work-order`, `factory-delivery`, `factory-decision`, `gaffer-outcome`, `factory-templates`, `home-waiting`.
- Looked at by hand from a fixture: 1440 px light and dark, 390 px light.

Not checked, and left alone on purpose.

- Folded, the suggestions hide a skipped-pin warning until See skills is pressed, as the chat composer already does.
- The bar still asks "What do you want to do?" on a running pipeline: about twenty assertions find the bar by that
  name. Copy for your agent is still both in the row and in the menu.
- 390 px dark was not looked at by hand; the suites cover dark on a phone.
