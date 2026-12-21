## VM-CLAUDE-SIGNIN-1: Claude Code in a VM is signed in one way at a time, from a file, with a renewed login (21 December 2026)

Why. The owner chose a model for Claude sign-ins in VMs: Claude Code is signed in either with an API key or with a
subscription login, one at a time; a subscription login is made once on the machine, which keeps its refresh token and
renews it; a VM is given the sign-in as Claude Code's own credential file with a stand-in in it, never as a variable,
and the machine's proxy swaps in the current value. Before this, both names could be handed at once, both were handed
as variables (a subscription token in `CLAUDE_CODE_OAUTH_TOKEN` limits Claude Code to inference), and the proxy was
given each real value once, when the VM started, so a subscription login stopped working when its token expired.

### 1. A subscription sign-in is routed to all the hosts it serves

`vmegress.DefaultRoutes` routes `CLAUDE_CODE_OAUTH_TOKEN` to `claude.ai` (account calls) and `mcp-proxy.anthropic.com`
(claude.ai's connectors) as well as `api.anthropic.com`. A routed host is allowed whether or not the fence's list has
it, so fenced machines need no change to their lists. An API key is still routed to `api.anthropic.com` only.

### 2. One Claude sign-in at a time

`reet agent vm signin set` of `ANTHROPIC_API_KEY` removes `CLAUDE_CODE_OAUTH_TOKEN` (with its routes and plain mark),
and the other way round, and says so. `TestOneClaudeSignInIsHandedAtATime`.
