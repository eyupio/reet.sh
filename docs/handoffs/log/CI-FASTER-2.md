## CI-FASTER-2: the web check sees a pull request's new colours again (22 December 2026)

Why. CI-FASTER-1 (#1303) took `npm run check` out of `terminal browser`, because the `checks` job of `image` runs it too.
But only `terminal browser` fetched the full git history, which the literal-colour test in `web/src/lib/theme.test.mjs`
needs to find what a pull request adds. In a shallow clone it checks `Logo.svelte` alone and passes. The review of #1303
pointed this out after it had merged.

What changed. `fetch-depth: 0` moved from `terminal browser` to `checks`. Nothing left in `terminal browser` reads history.

Checked. With `color: #ff00aa` added to `Account.svelte` and committed, the test passes in a clone of depth 1 and fails in a
full one, naming the file and the colour.

Left as it was. The test's pattern, `src/**/*.svelte`, does not match `web/src/App.svelte`, the one component directly under
`src`, so a colour added there is not caught.
