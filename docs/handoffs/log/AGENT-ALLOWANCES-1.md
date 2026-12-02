## AGENT-ALLOWANCES-1: show remaining provider allowances and scoped agent usage

The Usage page needs to answer what an account has left before the user starts a session. A machine is the source of a
provider reading. Session tokens describe recorded activity. Claude, Codex, OpenCode Go, GitHub Copilot and Antigravity
already have allowance readers. ClinePass and Ollama Cloud need their own reads.

1. Fix freshness across Home, Sessions, chat and Factory. Surface offline, failed and expired data as last known.
   Keep a reliable provider account identity across connectors when available.
2. Read the ClinePass five-hour, weekly and monthly windows on a signed-in connector. Read Ollama Cloud's current
   balance with the existing controller key, including purchased credits and legacy reset windows. Keep usage history
   independent of both provider reads.
3. Put Plan limits, Activity and Sources on the Usage page. Keep OpenCode Go's account windows in Plan limits and
   put controller OpenCode and Cline history in Sources. Keep the existing Cline bookmark and label the provider window
   actually returned by Ollama.
4. Verify approved browser access, provider failure and rate-limit states, same-account aggregation and freshness,
   mixed connector versions, and the layouts at phone and desktop widths. Use fixtures with no paid calls.

The OpenCode Console reader supports the workspace-bearing OAuth credential in its SQLite store. The request names
that workspace, and the account key combines the provider account and workspace identifiers. Older OpenCode Go keys
still work. Codex uses the existing allowance transport and reads additional model windows when the provider returns
them. Moving the Codex reader to the App Server remains a separate change. The ClinePass reader cannot determine
credits for a different billing provider, and Factory only uses that plan when a stage selects ClinePass.

Verification covered the Go account readers, usage collectors, API routes, persisted daily boundaries and Factory
balancing. The web check, Usage, chat usage, and agent sign-in browser suites passed with fixture accounts, including
320 px, 390 px, tablet and desktop layouts in light and dark. The strict docs build and rendered links also passed.
Live provider sign-ins and real balances were not used in verification.
