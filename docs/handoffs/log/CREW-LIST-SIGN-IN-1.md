## CREW-LIST-SIGN-IN-1: the crew list keeps agents with no sign-in found, and says so (3 December 2026)

Why. Over MCP on dev.reet.sh the crew list offered only Codex, Cline and Antigravity, while the saved crew ran on
OpenCode. Claude Code and OpenCode were hidden. The code hides any agent whose account probe says `none`, which is the likely
cause; the live machine's probe state was not read, so it is not confirmed. `none` only
means the places the probe reads held no sign-in: an API key or a provider key is invisible to it. The web page already
treats `none` as a warning, never a block, and a start never checks sign-in, so the list was stricter than everything
around it.

What changed (`internal/api/gaffer_crew_options.go`).

- `crewOptions` no longer skips an agent whose account state is `none`. It sets `SignInNotFound` on it (`json:"-"`, so
  the web route and the outside-agent prompt, which say nothing about sign-ins, are unchanged in shape).
- `reet_list_crew_options` shows `sign_in_not_found: true` on such an agent and adds one note, once, saying what it means
  and that the stage fails at launch if the agent is not signed in.
- `crewProblems` (a work order's crew over MCP, and the dry run) no longer refuses an agent for being signed out, so a
  crew naming Claude Code or OpenCode is accepted. An agent that cannot run a chat on the machine is still refused.
- Docs and the tool description: `docs/mcp.md`, `docs/factory.md`, the factory-contract skill, `mcp/src/server.ts` and
  the regenerated `internal/api/mcp_tools.json`.

Checked.

- `gaffer_crew_options_test.go`: the list holds claude, codex and opencode with only codex flagged; a start with
  `crew: heavy=codex/gpt-5/high` runs stage 0 on codex; when every agent has no sign-in found, all are listed and the note
  appears once. The refusal tests now use Cline, which the machine cannot run.
- The crew, MCP and dry-run Go tests pass.

Not checked.

- Not tried against dev.reet.sh, which runs the controller from before this change.
- A stage started on an agent that really is signed out was not run: it fails at launch as it did before this change.
- Antigravity is still listed though an MCP start can never give its folder trust (the dry run says so).

Left for later. Whether the account probe should read provider keys, which would make `sign_in_not_found` rarer.
