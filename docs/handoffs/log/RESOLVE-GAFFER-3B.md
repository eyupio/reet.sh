## RESOLVE-GAFFER-3B: Resolve one session's start in one place, and move Gaffer's tool onto it (19 December 2026)

The first slice of stage 3B in [the roadmap](../../roadmap.md). It resolves findings 1 and 2 of [start-matrix.md](../start-matrix.md),
and the Gaffer half of finding 9.

`internal/api/start_resolution.go` holds `resolveSessionStart`. It resolves one session's start before any machine is woken or asked, in
this order: a destroyed VM, the project check, the person's starred default (only for a route that asks for it), then the worktree. It
answers the create to send, what it filled in (`Applied`) and what blocks the start (`Blocking`). Delivery starts are not resolved here.

Gaffer's `reet_start_agent_session` is the first route on it:

- **Retries.** The request ID is a hash of the Gaffer turn and the tool's arguments. The gaffer package marks each call it makes with
  its turn (`gaffer.WithToolCall`, both on Allow and on an approval). A repeat in the same turn answers the session already started,
  with `already_started`; the same words in a later turn are a new start. A call with no turn still gets a random ID.
- **Defaults.** A blank model or effort is filled from the agent's starred default, through `gaffer.Service.SessionDefaults` (the same
  `launchDefaults.fill` a Factory stage uses). The answer lists what was filled (`applied`) and the effective model and effort.
- **A repeat keeps its defaults.** A repeat of a start already recorded takes the model and effort it was recorded with, not the
  star as it is now, so a star changed in between is not a conflict.
- **An unconfirmed effort is dropped.** OpenCode lists its levels only once a model is chosen, so an effort taken from the star can be
  refused for the model. The tool then asks once more without it, on a request of its own (`…-no-effort`), as a Factory stage does.
  An effort the call named is never dropped.
- **Destroyed VM.** The tool already refused one, as a machine it could not find. It now says the VM was destroyed.

Start an agent is not moved yet. `TestStartMatrixDirectSession` checks that the resolver, given Start an agent's request, resolves to
the create that route sent, and fills nothing in. That comparison is meant to stay in place when the handler moves.

**Checked:** `go vet ./internal/api ./internal/gaffer`. `TestStartMatrixGafferDefaultsOnRetry` covers the two review fixes, and each
fails without its fix. `go test -race` of the matrix, the VM tests and the gaffer tool tests. The new
assertions fail without the change.

**Not done:** Start an agent, Factory and MCP routes are not moved. The Factory starter's destroyed-VM check is still open. No microVM
code was touched: the destroyed-VM check reads the existing `goneVM`. No real agent, machine or provider was used.
