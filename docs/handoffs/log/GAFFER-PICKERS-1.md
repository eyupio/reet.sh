## GAFFER-PICKERS-1: Load provider models automatically and try missing effort levels at launch (2026-12-15)

Provider edits, key changes, local presets and chat choices use live discovery. Manual entry remains available
for unlisted models.
Factory now shares chat's start levels when a descriptor omits its thought-level list. Only an explicit list can
exclude an effort before launch. The existing live refusal path retries without the effort before sending a prompt.

Checked the web build, Svelte diagnostics, model and crew unit tests and Go effort tests. Browser fixtures simulate
provider responses and machine capabilities. No live provider credentials or live agent sessions were used.
