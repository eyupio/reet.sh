## OAUTH-RATE-1: Cap the MCP OAuth token and revocation endpoints per address (17 December 2026)

Why. `POST /oauth/register` has been held to 30 attempts a minute an address since it was added, but the matching
`POST /oauth/token` and `POST /oauth/revoke` were not. Both do a database lookup and the token endpoint does two token
mints and a store write, so an open quota from one address hands an attacker the whole of each as a flood channel. A
grant and a refresh token are 256 bits each, so guessing one is not practical; the cap is defence in depth and bounds
the work one address can cost.

What changed.

- `internal/api/mcp_oauth.go`: `oauthToken` and `oauthRevoke` take `s.oauthLimiter` with keys `oauth-token:<ip>` and
  `oauth-revoke:<ip>` as their first step, before the body is read, so a request that cannot fit the cap fails cheaply.
  Past the cap the answer is the same shape the rest of the OAuth surface uses: 429 with `error=temporarily_unavailable`
  and a short message. `oauthRegister` keeps its own key (`oauth-register:<ip>`) and is unchanged.

Tests. `internal/api/mcp_oauth_rate_limit_test.go` fills each key by hand and checks the token and revoke endpoints
answer 429 past it. The test was seen to fail (`token past the address cap: 401`) with the cap removed on `oauthToken`.
The rest of `TestMCPOAuth*` still passes, so a legitimate flow fits inside one minute's quota.

Not checked. No live MCP client ran through this: `go test ./internal/api/` is the whole check. The limiter's 30/min
is unchanged, so a client that refreshes within a minute keeps working.
