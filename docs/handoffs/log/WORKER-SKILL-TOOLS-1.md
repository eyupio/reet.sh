## WORKER-SKILL-TOOLS-1: a Factory stage's worker is given two read-only skill tools over reet's own MCP server (5 December 2026)

Why. A worker could not look up or load a skill by itself; it had only what its stage's opening prompt carried (E-11,
decision D5, after WORKER-MCP-DOCS-1).

What changed.

- Terminal protocol: feature `session-mcp` (`terminalproto.SessionMCPFeature`, the name the plan gives; every other
  feature ends in `-vN`), in `agreedControlFeatures` and `TestPrivateControlAdvertisesWorktreeBesideLaunch`. A machine
  claims it only to a controller that advertised it (`agenthealth.negotiateFeatures`) and reports
  `Capabilities.SessionMCP` (`sessionMcp`) only with it and ACP; `ValidateFor` refuses it otherwise.
- `terminalproto.Create.MCP *SessionMCP` (`mcp`, `URL` and `Token`), valid only with `Structured`, an http(s) URL ending
  in `/mcp` with no credentials, query or fragment, and a `reet_mcp_` token. `SessionMCP.String`/`GoString` leave the
  token out, so a create printed with `%v`, `%+v` or `%#v` never shows it.
- The broker drops `MCP` for a machine without the capability (it would refuse the field), and
  `ReserveTerminalCreateFor` stores a create's parameters without it, so the token is never stored and a retry under the
  same request with a new token is the same request. The machine's gate refuses a create with `MCP` on a generation that
  did not negotiate the feature (`LaunchOptionUnsupported`). `chatHost.openChat` passes it to `acpagent.Options.MCP`,
  in memory only; a reattach or swap builds its create without it.
- Connector: the `initialize` answer's `agentCapabilities.mcpCapabilities.http` is read, and `sessionRequest(spec, dir,
  resume, mcp, httpMCP)` lists `{"type":"http","name":"reet","url":…,"headers":[{"name":"Authorization","value":"Bearer
  …"}]}` only when both are there; otherwise `mcpServers` is `[]` as before.
- Store: MCP connection kind `session` (`store.MCPSessionKind`), `CreateMCPConnectionOfKind` (the plan's "kind
  argument"; `CreateMCPConnection` stays as the bearer form, so its many callers are unchanged), column `session_id`,
  `BindMCPConnectionSession`. A session connection must be read scope and last at most `SessionMCPLifetime` (24 hours).
  `MCPUserFor` accepts one only while its session is `creating` or `running` (as well as the usual account switch,
  expiry and revocation); `archiveTerminalOnClose` revokes it when its session ends or exits (a lost chat may be reopened,
  so it is refused while lost, not revoked). It is left out of `MCPConnections`, and update, the three switches and
  rotate do not touch it; revoke all does.
- API: `sessionMCPFor` mints the connection in `StartOutcomeSession` (`internal/api/mcp_session.go`) only for a chat, a
  request not already recorded, a machine whose stored capabilities have `SessionMCP`, and an account with MCP access
  on; URL `s.publicOrigin()` + `/mcp`. It is bound to the session in `CreateSessionReserved`'s hook, before the machine
  is asked, so it works from the first turn; one the call did not bind is revoked at once. The token is never logged
  (only errors without it) and is not in `auditTerminalLaunch`'s detail.
- `hostedMCP` lists only `reet_recommend_skills` and `reet_load_skill` for a session connection, and `executeMCP`
  refuses any other tool for it. Both run as the connection's account through `executeMCPBuddy`, with the same rules as
  any connection: `buddyLoad` (a SKILL.md over 12,000 bytes is refused, as for every connection; a stage holding such a
  skill names its installed copy in its prompt), and only that account's library.
- Docs: the WORKER-MCP-DOCS-1 paragraph rewritten in `docs/factory.md`, `docs/mcp.md` and `docs/skill-buddy.md`;
  `docs/mcp.md` has a section on the `session` connection.

Rulings.

1. Only Factory stages get the tools, as the plan's Implement step says (`StartOutcomeSession`); a chat a person starts
   gets none, and the docs say so.
2. The account's MCP access switch gates it: no connection is made while it is off, and pausing it pauses one already
   made. Without that, the master switch would not cover every connection.
3. The MCP tool list and descriptions did not change, so `mcp_tools.json` and the tool counts are unchanged.

Tests. `TestSessionRequestPassesTheEntryOnlyWhenAsked`, `TestStartPassesReetsMCPServerOnlyToAnAgentThatTakesIt`
(acpagent, fake agent); `TestSessionMCPRidesOnlyOnAChatAndNeverPrintsItsToken`,
`TestSessionMCPCapabilityNeedsItsFeatureAndChats` (terminalproto); `TestSessionMCPFollowsTheControllerAdvertisement`
(agenthealth); `TestCreateWithReetsMCPServerNeedsTheNegotiatedFeature` (terminalagent);
`TestASessionConnectionLivesWithItsSession` (store); `TestASessionConnectionSeesTwoTools`,
`TestASessionConnectionIsMadeOnlyWhereItCanBeUsed` (api).

Not built. A reattached or swapped chat gets no tools (its create is rebuilt on the machine); a pending create re-sent
after a reconnect is re-sent from its stored parameters, without the server. Whether an agent writes the server it was
given into its own session store is the agent's: the token ends with the session and within 24 hours.

Review fix (Judge a matched large skill for the agent that will start the stage). `sessionMCPFor` makes no connection
when the controller's public origin is not HTTPS, loopback HTTP included (`http://localhost:8080` is allowed for
terminals): a machine that reaches the controller another way would be told to send the token to its own localhost,
where another local program may listen. The stage then starts without the two tools, as on an older machine. Test: two
plain-HTTP origins in `TestASessionConnectionIsMadeOnlyWhereItCanBeUsed`.

Docs fix (Bring the skills docs in line with the final behaviour). `docs/mcp.md` says that a plain HTTP public address
gives a stage no connection, and notes the token's exposure honestly: reet keeps it in memory on the machine and sends
it only over the agent's own channel, but an agent adapter may pass its MCP settings to its CLI on a command line,
where another local user of that machine could read it while the stage runs (at most 24 hours, read only, only that
account's skills); it ends with the session. Whether any adapter does so was not checked.
