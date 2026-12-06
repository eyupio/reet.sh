# Usage

**More → Usage** shows what is left on provider accounts and what your agents reported using. It is available to
accounts that can start sessions.

## Plan limits

The page opens on **Plan limits**. Each agent shows the signed-in provider accounts reet can read, with the remaining
allowance and reset time for each window. The connector named under a reading is where it was checked. The allowance
applies to the provider account or workspace and can include use on other machines. **Check plan limits** asks the
connected machines to read again. Provider backoff still applies.

A remaining allowance can appear before an agent has run a reet session. If reet cannot find the sign-in, read the
provider, or refresh a past reset, the page explains the state. It labels saved figures **Last known**. Where a stable
account or workspace identifier is available, the same account on two machines appears once. When it is not available,
a reading may be listed by its source. See [agent sign-ins and plan limits](agent-accounts.md).

**Ollama Cloud** is read on the machine like the agents' plans: reet asks the Ollama app running there, which
answers for the account it is signed in to, or uses an `OLLAMA_API_KEY` in the connector's environment. It shows
what is left of the included credits with their renewal date, or the session and weekly windows on a legacy plan.
Purchased credits are a sum of money, not a share of an allowance, and are not shown. Nothing is set on the
controller for this.

The plan chips on Home, Sessions, chat and Factory link back here. **Settings → Agents → Usage** also links here.

## Activity

**Today**, **7 days** and **30 days** use the time zone in your profile and start at local midnight. The browser
remembers your choice. The page shows the agent totals, daily reports, the latest sessions behind the figures
and Gaffer’s own requests. Counts from a session that changed agents can contribute to multiple agent rows while
the overall session count includes that session once.

Agent activity is ranked by reported input and output tokens. Under an agent's tokens, a row also shows **Reasoning**
and a cost **as reported by the agent** when the agent reported them, and nothing at all when it did not: never a zero
or a dash. Grouped rows and the line under the title say the same, and a cost is shown one currency at a time, so
two currencies are never added into one figure. Agents with no reported activity can be expanded.
The session list shows each session's latest reported agent and model. It does not allocate earlier tokens to that
latest model. A stage's session is marked **Factory**. A removed session keeps its title. The list includes up to
200 sessions and says when there are more. The separate Gaffer section covers its own model calls.

## Sources

**OpenCode on the controller** and **Cline on the controller** use the selected dates and profile time zone.
These figures come from those agents’ local history, which can include work already counted in **Activity** or
work done outside reet. OpenCode shows the cost it recorded. Cline shows its token counts.

Both are read only on the machine the controller itself runs on, as the user the controller runs as. Another machine's
OpenCode or Cline history is not read, and a chat there counts only through what it reported, in **Activity**. An
OpenCode store whose layout this version of reet does not know is not shown as no usage: the card says it could not be
read, and why.

**Ollama Cloud activity** appears only when the controller has its own `OLLAMA_API_KEY`. It shows that account’s spend, requests and token totals for the provider’s own
rolling window. The card shows the exact interval in UTC. That scope can include work outside this reet instance.

## What the figures are, and their limits

The figures are the agents' own counts, passed on as numbers. reet works out no price of its own: a cost shown is the
figure an agent reported, not a bill.

- **They start when this version is installed.** Nothing before it was dated, so earlier use is not in any period.
- **Only chats report.** Claude Code, Codex and OpenCode report tokens in a chat. A Cline chat is not known to report
  any; Cline's figures here come from Cline's own history on the controller's host. Whether a Google Antigravity chat
  reports is not measured. Plain terminals, GitHub Copilot and machines whose reet does not report usage count nothing.
- **A chat's input does not include cached tokens.** Cline's and Ollama's history figures do.
- **A cost is the agent's own figure, not a bill.** By their published source, the Claude Code adapter and OpenCode
  report the cost of a chat so far, and Codex and Cline do not; whether a Google Antigravity chat does is not measured,
  and nothing here was measured on a real adapter. An agent reports a running total for the session, so a later report
  replaces the last one and the period shows what each report added, in the currency the agent used. If an agent's
  total falls, or the session changes agent or currency, the new figure counts as a new count and all of it is new.
- **The cost for a period can be low after an agent restarts.** A restarted count that begins above the old total
  looks like the same count rising, so only the rise is counted: the cost for a period can be low by the part of a
  restarted count that the old total already covers. The session's own stored cost is always the agent's last figure.
- **Reasoning tokens are their own figure.** By their published source, the Codex 2.x adapter and OpenCode report them.
  reet shows them beside input and output and does not add them to either; whether an agent's output already includes
  them is not known.
- **Cost and reasoning need an up-to-date machine and controller.** A machine or controller that does not have
  `acp-usage-v2` sends or shows neither, and its chats look as they did before. `acp-usage-v2` also needs
  `acp-usage-v1`, which is what sends a chat's usage at all, and a machine passes that on to its chat dispatcher only
  once the commit "Pass the four chat features on to the terminal dispatcher" is in the build. Without it a chat
  reports no usage, so no cost or reasoning either.
- **A turn that ends in an error or a timeout reports no tokens.**
- **A report made while a machine is disconnected from the controller waits for the next connection, in the machine's
  memory.** The connector keeps the newest 200, sends them in order once it reconnects (so the context figure catches
  up) and logs once how many it dropped if more came. A connector restart still loses what was waiting. Only a report
  certain not to have reached the controller waits: a report adds to the totals, so one whose send failed part-way
  (it may have arrived) is dropped rather than sent twice, and a report sent as the connection broke can still be lost.
- **Factory marks rely on the pipelines the controller keeps** (the latest 30). A stage's session from an older
  pipeline is still counted, but is no longer marked Factory or counted as a Factory stage.
- **Gaffer's figures go when a Gaffer conversation is deleted.**
- **Counts are kept for at least 90 days.** Rows older than 90 days are removed the next time that account reports
  usage (a few hundred at a time), so an account that reports nothing keeps its older rows until then. The 30-day
  view is always complete once reet has counted for 30 days.
- Removing a session from the history, forgetting its machine or revoking the machine does not remove what it
  reported; deleting your account does.

## Cline usage

The **Cline usage** bookmark also opens the standalone history on the controller with all available UTC days.
Both history views show input, output, cache-write and cache-read tokens and how many records were skipped. For
Cline that count is of the selected period; a file that cannot be read has no date, so it is counted in every period.

It reads the VS Code, Cursor and VSCodium extension task folders, plus `CLINE_DIR/data` (or `~/.cline/data`).
`CLINE_DATA_DIR` replaces those defaults. It tolerates missing folders, truncated sessions and malformed files, and
reads usage fields from those records. The plan reader uses the connector's Cline sign-in separately. Only completed requests count: partial requests, subagent entries, deleted
requests and entries without counters are skipped; a request whose model Cline did not record is grouped under
*Unknown model*. Where compaction removed per-message detail, the
session's manifest total is attributed to the session start. Cost is not shown, because reet has no reliable model pricing to check it.
The page reads `GET /api/v2/usage/cline` with the same account browser check as the Usage page.

## For administrators

The page reads `GET /api/v2/usage?from=<ms>&to=<ms>` (a browser account session, same origin; it answers while
remote terminals are off, as the session list does, and refuses viewers). The range must end after it starts and be
at most 92 days long. The answer is
`{from, to, since, sessionCount, agents, gaffer, sessions, more}`. `sessionCount` is the sessions that reported in
the range, each once. `agents` lists every agent the controller starts, zeros included, each with `reports`: `chat`
(it reports tokens in a chat) or `terminal_only` (it has no chat here); after them comes any agent the controller no
longer starts that has figures in the range, with `reports: retired`. An agent row and a group row (`by`) carry
`thought` (reasoning tokens) and `costs` (`[{currency, micros}]`, millionths of the currency, one entry per currency)
only when an agent reported them, and leave the keys out otherwise. Each token report is kept in the controller's
database (`terminal_usage_events`, each with the reasoning tokens and the cost it added since the session's last
report, `cost_micros` and `cost_currency`, an empty currency meaning no cost reported; the session's latest title,
machine name and project are in
`terminal_usage_sessions`); events older than 90 days are removed, a bounded batch at a time, when the same account's
next report is written. Pass `tz` as an IANA time zone to include daily buckets.

`/api/v2/usage/opencode` and `/api/v2/usage/cline` accept the same optional `from`, `to` and `tz` for controller
history. Call them without a range for their legacy whole-history UTC reports. `/api/v2/ollama/usage` is the rolling provider history
for a controller with its own key. These source routes use the same account
browser access as the Usage page.
