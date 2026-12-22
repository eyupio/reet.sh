## COLOUR-CHECK-APP-1: the literal-colour test reads App.svelte too (22 December 2026)

Why. The test in `web/src/lib/theme.test.mjs` that stops a pull request adding a literal colour to a component looked at
`src/**/*.svelte`. As a git path that needs a folder between, so it covered 285 of the 286 components and left out
`web/src/App.svelte`. Noted in CI-FASTER-2.

What changed. The path is `src/*.svelte`, in which git's `*` crosses folders. The test also checks that the path matches every
component git tracks under `src`, so a gap fails it. `App.svelte` holds no literal colour today.

Checked. With `color: #ff00aa` added to `App.svelte`, the old test passes and the new one fails, naming the file and the colour. A
nested component still fails it, and a clean tree passes. With the old path put back, the new check fails and names
`App.svelte`.
