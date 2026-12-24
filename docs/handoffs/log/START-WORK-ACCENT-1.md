## START-WORK-ACCENT-1: Deliver a change uses the same orange as Work with an agent (24 December 2026)

**What changed.** In `web/src/lib/home/StartWorkbench.svelte`, **Deliver a change** now takes the same
`class:primary={!quiet}` as **Work with an agent**. Both were already shared `.btn` buttons; only the agent button
carried the orange fill from `.btn.primary`.

**Colours.** The orange comes from the existing `--accent` design token in `web/src/app.css`, `#b84216` in both light
and dark. Before, **Deliver a change** was the neutral `.btn` fill (`--card`: `#262a24` dark, `#fffefb` light) with
`--ink` text. After, it is `#b84216` with `--accent-ink` (`#ffffff`) text, the same as **Work with an agent**. Hover
uses the shared `.btn.primary:hover` recipe (`color-mix(in srgb, var(--accent) 90%, var(--ink))`), focus uses the
shared `--focus` ring, and a disabled primary keeps the shared neutral fill. When the first-session guide is the one
filled step (`quiet`), both buttons stay plain as before.

**Tests.** `web/src/lib/home/startWorkbench.test.mjs` checks both buttons carry the same primary condition.
`web/tests/workbench.e2e.mjs` now dismisses the guide and checks computed rest, hover and focus-visible colours for
both buttons are the same in light and dark, including the white label.

**Checked:** `npm run test` (174 files passed), `npm run build`, and `svelte-check` (0 errors, 0 warnings). The browser
test could not run here because Chromium is not installed and its download is blocked in this environment.

**Not checked:** light and dark screenshots by eye, a real controller, or the live browser preview.

**Follow-up.** The browser test read the colours while their transition was still running, so it failed in CI. It now waits for
the finished orange first, and passed three times in a row.
