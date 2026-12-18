- **MCP OAuth token and revocation have a per-address cap**: `POST /oauth/token` and `POST /oauth/revoke` now share
  the same 30-per-minute limit that `POST /oauth/register` already had. Past the cap the answer is `429` with
  `error=temporarily_unavailable`. Grants and refresh tokens are 256 bits each, so guessing one is not practical; the
  cap is defence in depth and bounds the work one address can cost.
