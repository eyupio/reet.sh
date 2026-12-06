## USAGE-TRUTH-1: usage figures count only what the owning machine reports, keep earlier attempts, and say what they include (2026-12-05)

The commits a4f07c7, 327e97e, 2da07c7, ae87c20, aa712d4, 52cd5be, 8580c49, 8dbfef2, adbd540 and the one after
adbd540 ("Say what the usage figures include") make the usage and plan figures say what they measure.

What changed.

- Usage reported by a machine that does not own the session is dropped (a4f07c7).
- A Factory stage keeps the tokens of its earlier attempts through a send-back, a retry and a failover (327e97e,
  2da07c7). The stage shows them as "Earlier attempts".
- A plan window called "Other models" applies to a model that no named window matches. Antigravity's Gemini windows are
  named (ae87c20).
- Before the Factory balances a stage, it refreshes a machine's plan reading that is missing or over 30 minutes old. It
  does this once per machine per 10 minutes and waits at most 5 seconds (aa712d4, 52cd5be).
- A chat forgets its context size when its model changes, and the pane reads it again once the change is confirmed
  (8580c49, 8dbfef2).
- The Usage page can group its figures by model, machine or project (adbd540).
- The cached-tokens figure reads "Cached (read and written)" wherever the Usage page shows it, including grouped rows.
  `docs/usage.md` says which agents report, that a chat's input does not include cached tokens (Cline's and Ollama's
  history figures do), and that a turn ending in an error or a timeout reports no tokens. `docs/factory.md` points to
  that list instead of implying every agent reports.

Why. The audit found figures that were dropped, double counted or lost without saying so, and wording that implied
every agent reports tokens.

What was checked. `npm run check` in `web/` and the Usage browser suite (`web/tests/usage.e2e.mjs`), which now expects
the new header on an agent block and on a grouped row.

Not built. The form that uses the usage figures wants an owner's decision first: showing cost, and counting usage from
plain terminals, wait for it.

Not checked.

- No real agent was run. Whether a Cline or a Google Antigravity chat reports usage is not measured (check RC-8 in
  `docs/superpowers/plans/2026-12-05-agent-compatibility.md`). `docs/usage.md` says so in those words.
- The new header was not looked at by eye at 390 px in light and dark; the suite checks the page does not scroll
  sideways at 390 px in dark.
