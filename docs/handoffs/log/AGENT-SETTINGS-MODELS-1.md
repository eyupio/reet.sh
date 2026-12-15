## AGENT-SETTINGS-MODELS-1: Read machine model lists when Agent settings opens a picker (2026-12-15)

Personal settings → Agent settings shows machine model lists in both the default model and new favourite pickers. The models list endpoint now does one synchronous first read for any machine without a cached row, mirroring the single-machine models endpoint, while still serving cached rows without asking a machine. Missing machines are read concurrently.

Checked with the web build and Go tests covering cached rows, first reads and repeat reads. Live machine and provider behaviour were not tested.
