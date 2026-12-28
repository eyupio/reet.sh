# Usage

**More → Usage** shows what your agents used, where it went, and what each provider plan has left, on one page. It is
available to accounts that can start sessions.

## Running low

When a plan has 15% or less left, a card at the top says so: the plan with least left first, three at most, then how many
more there are. Press one to go to that plan under **Plan limits**. Nothing low, no cards. A figure kept from an earlier
reading is never called low.

## The period

**Today**, **7 days**, **30 days** and **90 days** use the time zone in your profile and start at local midnight. The
browser remembers your choice for your account. Dates are in the order chosen in your profile. The period's card shows:

- **Tokens**, and for 7 and 30 days how that compares with the same number of days before, up to the same time of day.
  The comparison appears only when reet has records for the whole of that earlier period.
- **Sessions**. A session that changed agents counts once here, and under each of its agents below.
- **Reasoning** and **Cost agents reported**, only when an agent reported them. Two currencies are never added together.
- **Tokens a day**, a bar for each day. Point at a day, tap it, or move along with the arrow keys, Home and End to read
  its figure, or that it has no reports. **Show as a table** lists every day in full. Today has no chart.

90 days is as long as reet keeps reports.

## Where it went

The same tokens by **Agent**, **Model**, **Machine** or **Project**: how many, the share of the whole, and the cost the
agents reported. An agent's row counts sessions; the others count reports, which is what the controller has for them.
Press a heading to sort by it, and again for the other way round. On a narrow screen, sorting is under **Sort**. Costs
in more than one currency can't be put in order, so that heading then can't be pressed.

**Choose a row** to see its sessions: those whose latest agent, model, machine or project it is, because that is all a
session records. A session that changed model counts under each one in the table, and only its last one in the list. The
choice is let go when you pick another grouping, or a period the row is not in. Clear it above the sessions to go back to
the row, and choose the next one.

Agents that reported nothing are named underneath, with the reason. **Gaffer's model requests** has its own section when
Gaffer made any, also when no agent has reported anything.

## Factory

What Factory finished in the period: a **delivery** is one pipeline whose stages are all done, and it belongs to the
period it finished in. From five on, figures over them all come first:

- **Usual time to finish**: the middle one, from the first stage starting to the last one done. It needs five whose start
  the activity log holds.
- **Waiting for you**: how much of all that time they stood waiting for your answer, review or merge approval.
- **Done first time** and **Sent back**: how many were never sent back, and how often the others were, by whom.
- **Reported tokens** and **Reported cost**, as the agents gave them. Two currencies are never added together.

Each says how many pipelines it rests on. What is not known is left out and said, never counted as nothing. Under five,
only the list is shown, because one long pipeline would be most of any figure over them all.

Then each pipeline, newest first, with its own figures. Press its name to open it in Factory. One that reet no longer
keeps stays in the list, without a link. Pipelines that stopped or failed and have not carried on are counted on a line
of their own and are in no other figure.

## Plan limits

One row for each provider account reet can read, with what is left of each window and when it starts again. The machine
named under a reading is where it was checked. The allowance belongs to the provider account or workspace, so it can
include use on other machines. **Check plan limits** asks the connected machines to read again; a provider that asked
reet to slow down is still given its time.

A plan can appear before its agent has run a session in reet. A figure kept from an earlier reading is labelled **Last
known**. Agents with nothing to read are listed at the end with the reason. Where a stable account or workspace
identifier is available, the same account on two machines appears once. When it is not, a reading may be listed for each
machine. See [agent sign-ins and plan limits](agent-accounts.md).

**Ollama Cloud** is read on the machine like the agents' plans: reet asks the Ollama app running there, which
answers for the account it is signed in to, or uses an `OLLAMA_API_KEY` in the connector's environment. It shows
what is left of the included credits with their renewal date, or the session and weekly windows on a legacy plan.
Purchased credits are a sum of money, not a share of an allowance, and are not shown. Nothing is set on the
controller for this.

The plan chips on Home, Sessions, chat and Factory link to this page, and so does **Settings → Agents → Usage**.

## Sessions in this period

Each session's latest reported agent and model, its tokens, how much of its context was left and when it was last active.
A stage's session is marked **Factory**. A session removed from the history keeps its title. The first 20 are shown, with
a button for the rest. The controller sends the latest 200, and the page says when there are more.

## Read from the controller

What the controller reads for itself, which can include work already counted above and work done outside reet. The section
is read when you scroll to it. **Details** opens a source in place, and one that could not be read has **Try again**.

- **Cline** and **OpenCode** come from those agents' own history on the machine the controller runs on, read as the user
  the controller runs as, for the period you chose and in your time zone. Another machine's history is not read: a chat
  there counts only through what it reported. OpenCode shows the cost it recorded; Cline shows token counts only. An
  OpenCode store whose layout this version of reet does not know is not shown as no usage: the row says it could not be
  read, and why.
- **Cline's Details** can switch from **This period** to **All recorded days**, and lists the folders read. **Refresh**
  reads them again.
- **Ollama Cloud** appears only when the controller has its own `OLLAMA_API_KEY`. It shows that account's requests,
  spend and tokens for the provider's own rolling window, and names that window in UTC beside them. The provider reports
  30 days at most, so with 90 days chosen the row says **Last 30 days**.

## Addresses

`/usage?by=model` (or `machine`, or `project`) opens on that grouping. `?view=activity`, `?view=plans` and
`?view=sources` open at **Where it went**, **Plan limits** and **Read from the controller**. `/usage/cline` opens with
Cline's details on all its recorded days.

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
  pipeline is still counted, but is no longer marked Factory or counted as a Factory stage. The **Factory** section does
  not depend on them: it comes from the activity log, which is kept for a year unless `REET_EVENTS_KEEP_DAYS` says otherwise.
- **A pipeline can be missing from the stopped line.** One cancelled before it started leaves no event, nor does one that
  was between two stages when you stopped further starts, or one whose first session was still being taken up. Failures to make a microVM are counted from the version that
  added this section on.
- **The cost of an old delivery can be low** when some of its sessions were removed from the history: their reports are
  kept for about 90 days.
- **Gaffer's figures go when a Gaffer conversation is deleted.**
- **Counts are kept for at least 90 days.** Rows older than 90 days are removed the next time that account reports
  usage (a few hundred at a time), so an account that reports nothing keeps its older rows until then. A period is
  complete once reet has counted for that long; until then the page says since when it has.
- Removing a session from the history, forgetting its machine or revoking the machine does not remove what it
  reported; deleting your account does.

## Cline's history

Cline's details show input, output, cache-write and cache-read tokens by model and by day, and how many records were
skipped. All recorded days are UTC days; a period uses your time zone. The skipped count is of the days shown; a file that
cannot be read has no date, so it is counted in every period.

It reads the VS Code, Cursor and VSCodium extension task folders, plus `CLINE_DIR/data` (or `~/.cline/data`).
`CLINE_DATA_DIR` replaces those defaults. It tolerates missing folders, truncated sessions and malformed files, and
reads usage fields from those records. The plan reader uses the connector's Cline sign-in separately. Only completed
requests count: partial requests, subagent entries, deleted requests and entries without counters are skipped; a request
whose model Cline did not record is grouped under *Unknown model*. Where compaction removed per-message detail, the
session's manifest total is attributed to the session start. Cost is not shown, because reet has no reliable model
pricing to check it.
The row reads `GET /api/v2/usage/cline`, with the same account browser check as the rest of the page.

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

The Factory section reads `GET /api/v2/usage/factory?from=<ms>&to=<ms>`, with the same access and range rules. It answers
`{from, to, since, stopped, deliveries}`: `since` is the oldest event of the account's activity log, and each delivery has
its `outcome`, `pipeline`, `title`, `finishedAt`, `tookMs` (absent when the log does not hold its start), `waitedMs`,
`waits`, `sentBack`, `usage` and `kept` (whether it can still be opened). The figures are worked out from the log at each
read; nothing is stored.

`/api/v2/usage/opencode` and `/api/v2/usage/cline` accept the same optional `from`, `to` and `tz` for controller
history. Call them without a range for their legacy whole-history UTC reports. `/api/v2/ollama/usage` is the rolling provider history
for a controller with its own key. These source routes use the same account
browser access as the Usage page.
