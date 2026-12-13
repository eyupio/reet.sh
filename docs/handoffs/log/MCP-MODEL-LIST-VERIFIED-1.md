## MCP-MODEL-LIST-VERIFIED-1: check OpenCode models before listing them (13 December 2026)

Why. With the refusal text from MCP-MODEL-REFUSAL-ACTUAL-1 deployed, a start on `opencode/beam-free` on dev said "it
started on opencode/big-pickle instead". OpenCode lists a model in its catalogue, then silently starts on its default
when the model is not available to the account. The crew options offered the model anyway.

What changed.

- `internal/terminalhost/models_verify.go`: after `opencode models`, each model of the `opencode` provider (the one whose
  availability changes on the server) is tried. A session is opened with that model in the config and the model the
  session reports is read back; one that reports another model is dropped from the list. A try that gets no answer
  leaves the model listed. Four tries run at once, the check is capped at 6 seconds and ends 11 seconds after the listing began (the controller waits 12), and an answer is kept for
  10 minutes, so a refresh does not open a session per model.
- `internal/terminalhost/models.go`: calls it for `opencode`.
- Tests: `TestListModelsDropsAnOpenCodeModelItWillNotStartOn`, `TestListModelsKeepsAModelItCouldNotTry`.

Measured with a real OpenCode: a model missing from its catalogue and a nonsense provider both start on
`opencode/big-pickle`; a listed free model starts on itself. A first listing of 11 models took about 7 seconds, and
models not tried before the cap stay listed until the next refresh.

Not done. Other providers (an account's own keys) are not tried, because a session start with them costs the same and
their availability does not change on the server. Other agents are not tried.

Check. `go test ./internal/terminalhost`. This runs on the machine agent, so the machine must be updated.
