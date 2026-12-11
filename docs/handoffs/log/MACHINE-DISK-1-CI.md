# MACHINE-DISK-1-CI: separate the Factory skills preview from saves in the browser test

The Stage 1 Gaffer settings check failed in `gaffer-outcome.e2e.mjs`. The plan
skills preview is a debounced POST to `/api/v2/gaffer/outcomes/check`; the
controller dry-runs the plan without saving or starting work. Depending on
browser timing, the test counted this request as a change before approval.

The fixture now serves that preview and the test waits for it before asserting
that the planning request was the only other POST before approval. Only the
exact dry-run POST is newly excluded from the write trace. The checks for a
single approved start and no premature outcome, session, grant or goal remain.
No production code or CI settings changed.
