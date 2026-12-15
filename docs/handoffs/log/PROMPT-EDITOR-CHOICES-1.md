## PROMPT-EDITOR-CHOICES-1: Prompt suggestions use model and effort dropdowns (15 December 2026)

The prompt editor's Suggested start fields had plain text boxes for Model and Effort, so they showed no
choices and did not read as the same choices the start dialogs use.

- Model and Effort in `web/src/lib/Prompts.svelte` are now selects. Model lists the chosen agent's catalogue
  hints, merged with the model lists the person's machines have stored (`GET /api/v2/models?tool=…`), and
  keeps a saved custom model as an option so editing never drops it. Effort lists the chosen agent's levels
  (`effortChoices(tool, true)`) and keeps a saved custom level for the same reason.
- The machine model read is cancelled when the editor closes or the agent changes, and a failed read leaves
  the catalogue hints and the saved value available.

Checked. `cd web && npm run check` (154 test files, svelte-check 0 errors and 0 warnings).

Not checked. No browser run of the prompt page; the change is in the Svelte template and its derived lists.
The Go suite was not run: no Go file changed.
