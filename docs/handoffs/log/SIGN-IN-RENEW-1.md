## SIGN-IN-RENEW-1: the machine renews a Claude Code or Codex sign-in that has run out (2 December 2026)

Plan limits were empty for signed-in agents. The sign-in was found, but its access token had run out, and reet never
renewed one, so on a machine where the agent had not run for a few hours nothing was asked and the page said the
sign-in had run out. The owner chose to have reet renew and save back, accepting a small risk to a sign-in.

What changed.

- `internal/agentaccounts/renew.go`: `signIn.renew`, called from `withLimits` when a token has run out, inside the
  same nine seconds as the question that follows. `renewClaude` and `renewCodex` read the agent's file again (a token
  that changed is used as it is), make the replacement file ready, spend the renewal token, and save by rename at
  0600, keeping every field they do not know (`map[string]json.RawMessage`). A link is followed.
- Claude Code: `POST https://platform.claude.com/v1/oauth/token`, JSON `grant_type`, `refresh_token`, `client_id`,
  `scope` (the file's own scopes). Both of Claude Code's renewal locks are taken first, as folders
  (`.oauth_refresh.lock` in its folder, and the folder's name with `.lock`); held by another, nothing is renewed.
- Codex: `POST https://auth.openai.com/oauth/token`, JSON `client_id`, `grant_type`, `refresh_token`; whichever of
  `id_token`, `access_token`, `refresh_token` the answer carries replaces the old, and `last_refresh` is stamped.
- A 400, 401 or 403 marks that renewal token dead for the process's life; any other failure waits five minutes.
- The requests, client ids, lock names and that both agents read a changed file again were read from the agents'
  own published clients: Claude Code 2.1.334 (npm, `strings` of the binary) and Codex's source of 14 October 2026
  (`codex-rs/login/src/auth/manager.rs`, `oauth/client.rs`, `auth/storage.rs`).

What was checked. `go test -race ./internal/agentaccounts` (request shape, save-back, kept fields, mode, locks
released, a held lock, a refused renewal asked once, a linked file), `./internal/terminalagent`,
`./internal/agenthealth`, `npm test`, `npx svelte-check`. `GOOS=windows` and `GOOS=darwin` build the package.

What was not checked, and matters. **No real account was used.** Nothing here was seen to be accepted by either
provider. Try it first on one machine with the agent closed. The remaining way to lose a sign-in is the provider
answering and the rename then failing; the replacement is made ready first to make that rare, and it is not
reported on the page (no protocol state for it).

Not built. Cline (its request is known, how its client saves the answer is not), Google Antigravity (needs the
client's own Google credentials), a sign-in held only in the macOS keychain, and Windows (the connector's accounts
handler is `linux || darwin`). `agent-accounts.e2e.mjs` and `account.e2e.mjs` had a sentence updated and pass
against a built UI.
