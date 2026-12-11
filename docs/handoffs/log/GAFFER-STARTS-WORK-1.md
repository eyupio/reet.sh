## GAFFER-STARTS-WORK-1: Gaffer starts agent sessions from its chat, and its chat portrait is animated (10 December 2026)

Why. The person asked for the mascot in the chat widget to move, and for Gaffer to start a Factory outcome or an agent
session when asked, then look after it. Factory starts already existed (`reet_start_outcome`); agent sessions did not.

What changed.

- `internal/api/gaffer_start_session.go`: a Gaffer-only tool, `reet_start_agent_session` (machine id or name, agent,
  folder, prompt, model). It is not in `mcp_tools.json`, so no MCP client gets it. It lists under "Sessions: start
  agents", starts off, and runs through `CallGafferTool` like the others (`gafferToolDefinitions`, `gafferToolSchema`).
  It starts a structured chat only: never YOLO, never past folder trust (that refusal tells the person to use Start
  agent), a worktree as any launch in a saved repository gets, a fresh request id each call, and the usual launch audit.
  A machine that reports per-agent descriptors must list the agent as available; an older one is left to the broker.
- Widget: `GafferChatPortrait.svelte` drives the existing `GafferAvatar` (same sprites, poses and repertoire as a session
  card) from the chat's last turn: idle, planning, responding, approval, error. The welcome shows it at 112 px (cap tip
  on open, click to nudge); the header handle shows the 32 px bust. The per-reply avatars stay as they were.
- New gesture `handover`: a job ticket with a tick leaves his chest to the right with a nod, played when a start tool
  arrives in the open chat (not for one read back on load).
- A ran `reet_start_agent_session` shows a card with "Look after it" (the floor's `GafferFloorReview`, automatic when
  standing permission is on) and "Open session"; a ran `reet_start_outcome` links to Factory. The welcome offers "Start an
  agent session" (see the onboarding note below).

Tests. `TestGafferStartsAnAgentSessionOnlyWhereTheMachineCanTakeIt`, `TestGafferStartsAReviewedAgentSession` (api);
`gafferStartedSession` in `gafferChat.test.mjs`. `gaffer-chat.e2e.mjs` and `gaffer-artwork.e2e.mjs` pass; welcome and the
started card were looked at in light, dark and at 390 px.

Not built. Gaffer does not set up the follow-up by itself after starting a session: goal setup stays a reviewed step the
person takes ("Look after it"), as everywhere else. The handover gesture has no browser suite of its own and was not
captured frame by frame.

Onboarding (same pull request). The general chat's welcome lists "Before I can start work for you" while a step is
missing: a provider (links to Gaffer settings, and stands in for the composer's "Nowt configured" block) and the start
tools. "Turn it on" saves the account's current tool choice plus the two starts as Ask me and three reads as Allow
(`reet_list_machines`, `reet_list_factory_projects`, `reet_list_factory`, which Gaffer needs to name a machine or
project); nothing already on is changed. "Just chat for now" hides the list per account
(`reet.gaffer.onboarded.v1.<id>`). The welcome keeps "New Factory outcome" (the Factory form) and "View Factory"; "Start an agent session", which puts a
starter line in the composer, shows only once the tools are on, and an empty chat opens scrolled
to the top. A failed tool read shows no list. Covered in `gaffer-chat.e2e.mjs`.
