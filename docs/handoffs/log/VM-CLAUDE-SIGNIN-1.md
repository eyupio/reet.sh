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

### 3. The sign-in is given to Claude Code in its own files

In a VM, `terminalhost.PrepareClaude` runs before each session through `reet session-env` and before each chat. It
writes a handed subscription token into `~/.claude/.credentials.json` as `claudeAiOauth`, with `expiresAt` in 2100 (the
host renews the real token, so Claude Code in the VM never tries), a placeholder refresh token, the scopes the host
hands as `REET_CLAUDE_SCOPES` (`user:inference` when none are known, as for a `claude setup-token` token) and the plan
as `REET_CLAUDE_PLAN` when known. It removes `primaryApiKey` from `~/.claude.json`, which Claude Code would prefer. A
handed API key goes into `~/.claude.json` as `primaryApiKey`, and `claudeAiOauth` is removed. It also marks Claude
Code's first run done and the session's folder trusted. Other fields are kept; a VM handed no Claude sign-in keeps
whatever Claude Code holds. `HandedEnv` never hands `CLAUDE_CODE_OAUTH_TOKEN` as a variable, and `claude` started
through `reet session-env` is not given `ANTHROPIC_API_KEY` as one (it would ask whether to use it). Other agents,
and a `claude` typed in a plain shell, still get the key as a variable. Tests in `claude_signin_test.go`.

Rewriting the file before every start stands in for a 30-second restore loop: Claude Code empties its credentials
after a refusal and stays signed out until it starts again, so the next start is what matters.

### 4. `reet agent vm signin claude` signs in to a Claude plan on the machine

New package `internal/claudesignin`: the code-paste sign-in Claude Code's own client uses (PKCE S256, its client ID
and callback page, scopes `user:profile user:inference user:sessions:claude_code user:mcp_servers`), exchanged at
`platform.claude.com/v1/oauth/token`, as `agentaccounts` renews. The sign-in is kept in `claude-signin.json` beside
the machine's enrolment, 0600, replaced by rename, under a lock (`claude-signin.json.lock`, `filelock`) taken for
every write. `Current` gives the access token, renewing it first when it has under 5 minutes left or was just refused,
reading the file again under the lock so a token another process renewed is used, not renewed again. A renewal that
fails is not tried again for a minute, and the old token is given while it lasts; after that `ErrSignedOut`.

`reet agent vm signin claude` needs the fence (the proxy renews it; unfenced, the token would enter the VM), prints the
page, reads the pasted `code#state`, and removes `ANTHROPIC_API_KEY` and `CLAUDE_CODE_OAUTH_TOKEN` from what VMs are
handed. `signin set` or `signin remove` of either name signs it out. `status` lists it as
`CLAUDE_CODE_OAUTH_TOKEN (signed in here)`. Tests: `internal/claudesignin`, `agent_vm_claude_test.go`.

The plan (Pro, Max) is not known from the token answer, so `REET_CLAUDE_PLAN` is not handed yet; Claude Code then
shows no plan name. Asking the profile endpoint for it is left open.
