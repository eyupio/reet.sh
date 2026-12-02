# Usage that is read on the machine, and machines that go when removed

2 December 2026. Three changes, in the order they will be built. Each is its own commit and can ship alone.

## Why

The reet instance is hosted; the agents and their sign-ins live on the machines. Today:

- **Plan limits are empty** for Claude Code, Codex, Cline and Google Antigravity even though each agent is signed in.
  The machine finds the sign-in, but the access token in it has run out, and reet was built never to renew one
  (`internal/agentaccounts/accounts.go`, "nothing is sent with a token that has run out"). An idle machine's token is
  nearly always out, so the page says "sign-in has run out" and shows nothing.
- **Ollama Cloud is the one provider read by the instance**, with `OLLAMA_API_KEY` set on the server. Every other
  provider is read by the machine's reet and only percentages reach the instance.
- **A forgotten machine stays** under Machines → Sync, on the Usage page and in the page headline. Forget deletes
  inventory reports only; the enrolment stays, and with the Inventory card gone there is no way left to revoke it.

## Goals

1. Removing a machine removes it everywhere.
2. Ollama Cloud is read on the machine, like the other six, and merged across machines the same way.
3. A signed-in agent shows its plan limits whether or not it ran recently.

Not goals: moving the Sources tab's controller-side history readers (OpenCode, Cline) to machines; a per-machine
breakdown of usage; carrying money figures in the machine protocol.

Would make this a failure: an agent signed out by reet; a credential leaving the machine, or appearing in a log.

## 1. Remove machine

Decided: remove everywhere.

- `ForgetMachineFor` also ends each enrolment for that host, with exactly what **Revoke** does today (waiting jobs
  cancelled, desk panes cleared, terminal sessions gone by cascade, the `sync_agents` row deleted). One transaction.
- The action is renamed **Remove machine**. Its confirmation says: inventory, enrolment and its sessions here go;
  files on the machine stay; enrol it again to bring it back. **Revoke live access** stays as it is.
- Machines already forgotten (Elitebook, the ThinkPad) have no Inventory card. A row under **Sync** for a machine
  with no inventory gets a **Remove machine…** button that calls the same route. No automatic sweep: a machine that
  has enrolled but not yet scanned looks the same in the database and must not be deleted.

## 2. Ollama Cloud on the machine

The Ollama app itself answers `GET /api/balance` on its local address, signed with that machine's own Ollama sign-in
(seen in Ollama's published source, `server/routes.go` `BalanceHandler`). reet handles no key for it.

- New reader `ollama` in `internal/agentaccounts`, in this order:
  1. the local Ollama app: `GET http://127.0.0.1:11434/api/balance` (or the loopback address `OLLAMA_HOST` names; a
     non-loopback `OLLAMA_HOST` is not asked), no `Authorization` header;
  2. else `OLLAMA_API_KEY` in the connector's environment: `GET https://ollama.com/api/balance` with the key as bearer.
  No app and no key: *No sign-in found*. App answers 401: not signed in. 404 (an older app): no plan to read.
- The answer becomes the existing percentage windows: session and weekly as they are; included credits as a month
  window (`used = (allowance − balance) / allowance`, resetting at the period's end). Parsing moves over from
  `internal/ollamacloud/balance.go` with its checks.
- **Purchased credits (a dollar balance) are not shown**: the machine protocol carries percentages only. My call;
  adding a money field is a protocol feature of its own if wanted.
- The account's name, where the app gives one (`POST /api/me`), is its label and merge key, so the same account on
  two machines is one card. Without it, a card per machine, as for other providers.
- The instance side goes: the `OllamaCloudBalance` card, `GET /api/v2/ollama/balance`, and the "set OLLAMA_API_KEY on
  the reet server" wording. The Usage page shows **Ollama Cloud** as a plan card from what machines report.
- The **Sources** activity card (requests, spend, tokens from `GET /api/v2/ollama/usage`) stays for an instance that
  already has a server key, and is hidden when none is set. My call: it keeps working for whoever uses it, and no
  one is told to set a server key.

## 3. Renewing a sign-in on the machine

Decided: reet renews and writes back, as the agent would.

What each agent's own client does was read from its published client (versions: Claude Code 2.1.334, Codex source of
14 October 2026, Cline CLI 3.0.76):

| Agent | Renewal request | Notes |
| --- | --- | --- |
| Codex | `POST https://auth.openai.com/oauth/token`, JSON `{client_id, grant_type: refresh_token, refresh_token}` | Answer may carry new `id_token`, `access_token`, `refresh_token`; written into `auth.json` (0600) with `last_refresh`. A running Codex reloads `auth.json` from disk on a refused request before renewing itself. |
| Claude Code | `POST https://platform.claude.com/v1/oauth/token`, JSON `{grant_type: refresh_token, refresh_token, client_id, scope}` | Renewal token rotates. Claude Code takes a lock in its folder, reads the file again, and treats a changed token as "another process renewed". reet takes the same lock. |
| Cline | not built | The request is `POST https://api.cline.bot/api/v1/auth/refresh`, JSON `{refreshToken, grantType: refresh_token}`, but how its client saves the answer in `providers.json` could not be confirmed, and a sign-in file is no place to guess. |
| Google Antigravity | not built | Its renewal needs the client's own Google credentials, which I could not confirm. It keeps saying the sign-in has run out. |
| OpenCode, Copilot | not needed | Their credentials read here do not expire this way. |

Rules, replacing "a sign-in is never renewed":

- Renew only when limits were asked for, the token has run out, and a renewal token is in the **file**. A sign-in
  held only in the macOS keychain is not renewed in this version (reet has no reviewed way to write it back).
- Read the file again immediately before renewing; if its token changed, use that and renew nothing.
- Write back to a temporary file in the same folder, then rename over the original: mode 0600, every field reet does
  not know kept as it was. If the write fails after the provider answered, say so plainly on the page (the agent
  will need signing in again); this is the one way reet can cost a sign-in, and the lock and re-read are there to
  make it rare.
- A renewal the provider refuses for good (`invalid_grant`, 401) is not tried again with that renewal token.
- At most one renewal per agent per five minutes. No token in a log, an error or the protocol; the protocol is
  unchanged.
- `docs/agent-accounts.md` is rewritten where it says reet never renews.

## Approaches considered for 3

- **Renew and write back (picked).** The only one that shows figures on an idle machine.
- **Never renew; keep last-known figures on disk.** No risk to a sign-in, but stale or empty on idle machines, which
  is the complaint.
- **Renew only where renewal tokens do not rotate.** Covers Antigravity alone, the one whose request is unconfirmed.

## Not checked, and cannot be from here

No real account was used. The requests above are what the agents' clients contain, not what a provider was seen to
answer. The first run on a real machine is the test: try it on one machine, with the agent closed, before the rest.

## Left to the builder

Exact copy, the Usage page's card for a tool that is not a started agent, the lock file's form for Claude Code (read
from its client before writing code), tests with stand-in providers as the existing readers have.
