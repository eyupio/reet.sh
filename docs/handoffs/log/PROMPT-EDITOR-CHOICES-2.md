## PROMPT-EDITOR-CHOICES-2: record the prompt dropdown merge and cover it in the browser (15 December 2026)

[PROMPT-EDITOR-CHOICES-1](PROMPT-EDITOR-CHOICES-1.md) merged as
[#1188](https://github.com/eyupio/reet.sh/pull/1188), commit `ac73398d2d1e0ac288801f2925e4ab057ac441bf`.
All required checks passed, Codex review had no findings, and the pull request was squashed and merged.

Its browser regression now lives in `web/tests/prompt-editor.e2e.mjs`, added to `web/tests/ci-terminal-ui.txt`.
It checks that an edited prompt opens with its saved model and effort selected, lists the chosen agent's
catalogue models and the machines' saved models (through `GET /api/v2/models?tool=…`), lists the agent's
effort levels, saves a changed choice, and fills both dropdowns for a new prompt.

Checked: the browser suite against a production build with Playwright Chromium. Not checked: the Go suite
was not run, as no Go file changed.
