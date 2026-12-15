## AGENT-SETTINGS-MODELS-1: Read machine model lists when Agent settings opens a picker (2026-12-15)

Personal settings → Agent settings shows machine model lists in both the default model and new favourite pickers. The models list endpoint now does one synchronous first read for any machine without a cached row, mirroring the single-machine models endpoint, while still serving cached rows without asking a machine. Missing machines are read concurrently.

The models list route now applies the same-origin read guard because it can initiate remote reads, with a test that a cross-site request is refused without reaching a machine. The skills-prune retry browser test now polls for its recorded POST instead of racing the route handler. Checked with the web build and Go tests covering cached rows, first reads, repeat reads and cross-site refusal. Live machine and provider behaviour were not tested.
