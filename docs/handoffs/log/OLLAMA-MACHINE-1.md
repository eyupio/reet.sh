## OLLAMA-MACHINE-1: Ollama Cloud's allowance is read on the machine (2 December 2026)

Ollama Cloud was the one provider the controller read itself, with `OLLAMA_API_KEY` on the server. On a hosted
controller that is the wrong place: the sign-in is on the machines. It is now read as the other plans are.

What changed.

- `internal/agentaccounts/ollama.go`: a seventh reader. A sign-in is the Ollama app's key file being there
  (`~/.ollama/id_ed25519`, never opened) or `OLLAMA_API_KEY` in the connector's environment. For limits it asks the
  app on this machine, `GET /api/balance` with no credential (the app signs to Ollama Cloud itself; seen in Ollama's
  published source, v0.40.20-rc1, `server/routes.go` `BalanceHandler`), then `POST /api/me` for the name. When the
  app gives no figures and a key is set, it asks `https://ollama.com/api/balance` with the key. Only a loopback
  `OLLAMA_HOST` is asked. `send` no longer sets an empty `Authorization`.
- The answer is the existing percentage windows: session, week, and included credits as a month window labelled
  *Included credits*. Purchased credits are money and are left out; the protocol carries percentages only.
- `terminalproto.OllamaAccountFeature` (`ollama-account-v1`): the tool id `ollama` is not an agent reet starts, so
  `AgentAccount.valid` admits it by name, and the connector leaves the entry out for a controller that did not
  advertise the feature (`internal/terminalagent/conn_accounts.go`), whose decoder would refuse the whole answer.
- `internal/agenthealth/agent.go` carries the feature from what the controller advertised to the terminal
  dispatcher (`cfg.ollamaAccount`), as it does the account identity feature. The first push left this out, so the
  entry was stripped on every real connection; a review caught it.
- Controller: `GET /api/v2/ollama/balance`, `ollamacloud` balance code and `OllamaCloudBalance.svelte` are gone. The
  Usage page lists `ollama` among its plan cards. The Sources activity card stays for a controller with its own key
  and is hidden when it has none (`OllamaCloudUsage.svelte`).

What was checked. `go test ./internal/agentaccounts ./internal/terminalproto ./internal/terminalagent ./internal/api
./internal/agenthealth ./internal/terminalbroker`, `npm test`, `npx svelte-check`, and `web/tests/usage.e2e.mjs`
against a built UI.

What was not checked. No real Ollama app or account was asked: the app's routes are from its source, and the balance
document's shape is the one the removed controller reader parsed. Light and dark at 390 px are covered by the suite's
own passes only. The same account on two machines is one card only when the app names it (the card's key is
`tool@host` otherwise; there is no opaque account key for Ollama).
