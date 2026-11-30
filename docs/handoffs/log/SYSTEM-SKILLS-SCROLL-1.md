## SYSTEM-SKILLS-SCROLL-1: System skills editor scrolls on its own and keeps Save in reach (2026-11-30)

The System skills page put the catalogue and editor in one page scroll. The editor was a sticky
element taller than the viewport, so its lower fields and Save could not be brought into view.

Pull request: #1015 (`reet/reet-62bca9043fd597561f78fe9bb5094bc4`).

**What changed (`web/src/lib/AdminSystemSkills.svelte`)**

- The catalogue and editor are now two independent scroll panes on a desktop-sized viewport
  (`position: sticky`, capped at `calc(100dvh - 32px)`, each with its own overflow). The left list no
  longer moves the editor, and a long list scrolls inside its column.
- The editor is a flex column: the fields scroll in `.editor-scroll`, and `.actions` (Save, Cancel,
  Restore repo default) is pinned to the editor's foot. Save is visible without scrolling the page.
- Save is now the primary button, matching the save dock on the Skills page.
- Selecting a skill (or New) resets the editor's scroll to the top so a new skill never opens
  mid-form, and brings the editor to the sticky line when it starts below the fold, so its pinned
  actions are on screen without a separate page scroll.
- Below 800px the layout falls back to one column with the page scrolling as before, since the
  editor is the whole page there.

**Checked**

- New browser suite `web/tests/admin-system-skills.e2e.mjs` (added to `web/tests/ci-terminal-ui.txt`): at
  1440x720 it selects a skill, pins the layout, scrolls the editor to its last field and asserts Save is
  still in the viewport and the editor fits the screen; it then scrolls the catalogue and editor
  separately and asserts neither moves the other.
- `svelte-check`: 0 errors, 0 warnings. `npm run test`: 138 files pass. `npm run build` succeeds.
- Looked at the rendered page in the built preview at 1440x900, 1440x720 and 390x844: actions stay
  pinned while the editor scrolls, the catalogue scrolls alone, and the phone keeps the single
  page flow.
- The Impeccable detector over the changed file returns no findings.
