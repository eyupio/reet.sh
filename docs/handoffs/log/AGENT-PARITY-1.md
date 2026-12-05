## AGENT-PARITY-1: the controller asks a machine for models only where the agent can list them, and GitHub Copilot is named wherever an agent is looked up (2026-12-05)

The commit 0a84897 and the commit after it ("Name Copilot wherever an agent is looked up") bring the newer agents level
with the first three where reet looks an agent up.

What changed.

- The controller asks a machine for a model list only for an agent that has a command to list them (0a84897).
- Gaffer's context names a Copilot session's worker "copilot". Before, it read "unknown". A Copilot session has no chat
  today, so the name matters only once it can be shared.
- The desk pane's agent names include GitHub Copilot.
- `chatToolName` knows every agent in the catalogue by the catalogue's name, and shows any other tool by its id. It
  used to say "OpenCode" for a tool it did not know. It keeps its own table because `web/src/lib/terminal/api.ts` may
  import only `./inflight`; a test beside it compares the table with the catalogue so the two cannot drift.
- Machine settings lists "Installed agents" from the launch tools the machine reports, and no longer guesses an agent
  from a skills folder. A machine that has not connected for terminals lists none.
- The unused `TOOLS` list in `web/src/lib/agentLaunch.ts` is gone. Only its own test used it.

Why. Copilot, Cline and Google Antigravity were added after several small lookup tables were written, so they read as
unknown or as the wrong agent in a few places.

What was checked. `go test ./internal/gaffer`, `npm run check` in `web/`, and the add-machine browser suite, which now
shows Cline for a machine that reports it and no agent for one that has only a skills folder.

Not built. These wait for the owner's decisions: setup, skills and fleet copy for Cline, Google Antigravity and GitHub
Copilot, and a Gaffer chat for GitHub Copilot. Waiting detection and the question card for the newer agents need each
agent run for real, which was not possible here.

Not checked. No real agent was run.
