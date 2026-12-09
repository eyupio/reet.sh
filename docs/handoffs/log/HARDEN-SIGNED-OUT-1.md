## HARDEN-SIGNED-OUT-1: long names on the signed-out and consent pages, and one wording for "could not reach reet" (9 December 2026)

Why. A sweep of the signed-out pages (welcome, sign in, sign up, set up, token, reset, join, public list, community), the
connection-request page, and Account MCP access and API tokens, with 200-character unbroken names and with every request
failing (500, 429, aborted), at 320, 390 and 1280 px.

What changed.

- `PageHeader.svelte`: in the stacked header (up to 1000 px) `.copy` is capped at the header's width. Without the cap a
  long title made every page that uses the header as wide as its longest word. The lede wraps too.
- `AuthCard.svelte`: title and lede wrap; the single column is `minmax(0, 1fr)`. `Join.svelte`: the refusal wraps.
  `MCPConsent.svelte`: the client name, account and callback host wrap. `PublicList.svelte`: the description and list
  note wrap, and the title is `position: relative` so its visually hidden "(opens skills.sh)" label stays inside the
  clipped title (an absolutely positioned label after a long no-break title put the page at 1946 px).
- `App.svelte`: `/l/<malformed escape>` no longer throws while the shell starts; the slug is read as it stands.
- `api.ts`: `req` throws `NetworkError` (a `TypeError`, so callers that tell "never arrived" apart still work) with one
  sentence when `fetch` fails, instead of the engine's own "Failed to fetch" / "Load failed". An abort passes through
  untouched. `describeError` lets the name through.
- Tests: `web/tests/signed-out-long.e2e.mjs`; a `NetworkError` case in `skillsPageApi.test.mjs` and `contentReview.test.mjs`.

Not done. The `/l/%E0` guard has no test (the preview server answers that address itself). Sign-in forms were read, not
driven with failing submits. Account MCP access and API tokens already coped with long names and every failure.
