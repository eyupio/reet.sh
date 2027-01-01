## MCP-LOOKUP-1: an MCP token is looked up by its hash (1 January 2027)

Why. Every MCP request asks whose its token is (`Store.MCPUserFor`). The query matched one of three kinds of connection
with an `OR`, which SQLite could not answer from an index, so it read every connection ever made. A connection's row is
kept after it is revoked, and each Factory stage's session makes one, so each request got slower with every stage run.

What changed. The query now starts from the connections the hash can name, found by the unique index on
`mcp_connections.hash` and the primary key of `mcp_oauth_access`. Every condition it had is still applied after that, so
who is let in has not changed. There is no new index and no migration.

Checked. `BenchmarkMCPUserPastRevokedConnections`, with 5,000 revoked connections: 0.53 ms to 0.17 ms a request, most of
what is left being the write of `last_used_at`. `TestAnMCPTokenIsLookedUpByItsHashAndNotByReadingEveryConnection` was
seen to fail without the new condition. The existing MCP tests cover the three kinds.

Not changed. Revoked connections are still kept for good; nothing prunes them.
