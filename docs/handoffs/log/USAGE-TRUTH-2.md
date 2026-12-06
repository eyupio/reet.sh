## USAGE-TRUTH-2: the Usage page keeps and shows the cost and reasoning tokens an agent reports (2026-12-06)

The commits "Carry reasoning tokens and the agent's own cost on a usage report", "Read the reasoning tokens and cost an
agent reports", "Send reasoning tokens and cost only to a controller with acp-usage-v2", "Keep an agent's reasoning
tokens and cost beside its other usage", "Advertise acp-usage-v2 and pass it on to the chat dispatcher" and "Show the
reasoning tokens and cost an agent reports on the Usage page" make the audit's USE-6 true: cost and reasoning tokens
were reported by some agents and dropped.

What changed.

- A new negotiated feature, `acp-usage-v2` (`terminalproto.ACPUsageV2Feature`), adds `thoughtTokens`, `costMicros` and
  `costCurrency` to the usage report (`terminalproto.ACPUsage`, all `omitempty`). The controller advertises it
  (`internal/api/private_control.go`) and the connector passes it on to the chat dispatcher
  (`internal/agenthealth/agent.go`). The machine sends the fields only on a connection that has both `acp-usage-v1` and
  `acp-usage-v2`, and a report left with nothing a v1 controller can take is not sent. A report with a currency and no
  amount is valid: it is a cost of zero the agent reported.
- The connector (`internal/acpagent/usage.go`) reads `thoughtTokens` from a prompt result's usage (and the snake-case
  spelling) and `cost` (`amount`, `currency`) from a `usage_update`. The amount is read exactly as whole millionths
  (`math/big`, rounded half up), never through a float; a string, a negative number, a number past a million units, an
  exponent past 30 or a currency that is not three capital letters is no cost, and the context figures on the same
  update are still read.
- The store (`internal/store/store_terminal_usage.go`) adds reasoning tokens per report and replaces the session's cost
  with each new figure, because it is a running total. A cost in another currency replaces both amount and currency.
  A session that never reported a cost has an empty currency, which is not a reported zero (a currency and no amount).
  Two columns more on each of `terminal_session_usage` and `terminal_usage_events` (`thought_tokens`, `cost_micros`,
  `cost_currency`) are added by the existing check-then-`ALTER TABLE` pattern, with defaults, so rows from before read
  as no reasoning and no cost.
- Each dated event keeps what its report added to the cost, so a period's cost is a sum of events, in each currency on
  its own. A total that rises adds the rise; a total that falls, or arrives in another currency, counts all of it as
  new (the agent began counting again). A report that only moves the cost is dated, so a turn that failed after the
  agent priced it still shows; it is not counted as a report of tokens (`Turns`, the daily report count).
- `GET /api/v2/usage` rows for an agent and for a group (`by` model, machine or project, and agent) carry `thought` and
  `costs` (`[{currency, micros}]` in the order of the codes), left out when nothing was reported.
- The Usage page (`web/src/lib/usage.ts`, `UsagePage.svelte`) adds "Reasoning N" to a row's tokens and a line "Cost
  US$0.04 as reported by the agent" under it, in an agent's row, a grouped row and the line under the title. Several
  currencies are listed each on its own; a cost is only added to another in the same currency. A row with neither shows
  neither: no zero, no dash. `docs/usage.md` says which agents report them and that a cost is the agent's own figure,
  not a bill.

Why. The audit (USE-6) found cost (the Claude adapter, OpenCode) and reasoning tokens (Codex 2.x, OpenCode) reported and
dropped. The owner chose to show the price, labelled as the agent's own report.

What was checked.

- Written first and seen to fail: the wire type and its limits (`acp_usage_test.go`), the connector's reading of both
  figures including exact rounding and hostile amounts (`usage_test.go`), the sender's gating by negotiated feature
  (`chat_usage_test.go`: a v1 controller's encoded report has none of the three keys, and a report with only v2 figures
  is not sent to it), the two feature lists (`usage_v2_test.go` and the worktree test's expected header), the page's
  wording (`usage.test.mjs`) and the Usage browser suite's `cost` section (390 px and 1440 px, light and dark).
- Written after the code and checked by removing the behaviour: the store tests (a mutation that added the cost instead
  of replacing it, and one that replaced the reasoning instead of adding it, each failed), the broker test, the API test
  (dropping either the agent's or the group's fields failed it), the fake adapter's `usage-cost` scenario test (ignoring
  the cost failed it) and the browser suite (removing the cost line failed it).
- Per-currency sums by agent and by model, the daily report count, a total that falls or changes currency, a reported
  zero against no cost, and rows from before the migration are in `store_usage_test.go` and
  `store_terminal_usage_test.go`.
- `go build ./... && go vet ./...` and the tests of the packages touched; `npm run check` in `web/`.

Not checked.

- No real adapter was run. The shape of `cost` and `thoughtTokens` is read from the adapters' published source and the
  repository's captured probes (`docs/research/agent-compatibility-audit.md`), not measured.
- Whether an agent's output tokens already include its reasoning tokens is not known; the page adds them to neither.
- A per-session cost is not shown on the session list or a chat's usage line. The controller keeps it per session
  (`terminal_session_usage`) and `GET /api/v2/terminal/sessions/{id}/chat/usage` returns it, but no page reads it.
