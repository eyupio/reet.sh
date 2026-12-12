## FACTORY-OPENCODE-EFFORT-1: keep the requested effort on mixed machines (12 December 2026)

The machine reports whether any adapter describes options. Codex can set that flag while OpenCode supplies
its levels only once a model is selected. Factory used to discard high before OpenCode could confirm it.

In internal/gaffer/outcome_effort.go an empty descriptor now leaves the decision to the session start.
An explicit list of levels and a refusal at launch still use the existing fallback rules.

The mixed Codex and OpenCode case in outcome_effort_test.go failed against the original code and passed
with the change. It checks both the launch request and the stored Code stage.
