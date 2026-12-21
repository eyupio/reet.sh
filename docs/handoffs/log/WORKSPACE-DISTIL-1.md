## WORKSPACE-DISTIL-1: The session workspace panel says each thing once (21 December 2026)

**What changed.** The panel's Overview repeated itself: what the agent was running was in the Gaffer card, the headline
and an "In progress" block; the pull request's state was in Progress and again in the card's verdict and Details fold;
"Open pull request" was on screen twice.

- `ContextPanel.svelte`: the title, the machine line and the tools are one header block when docked (as a sheet, Close
  details keeps the title's row, so it is still the first control in the sheet). The tabs lost their icons and the
  Changes count and GitHub dot sit beside the word; the count used to be drawn over "Changes". The Changes view lost
  its "Changed files" heading, which the totals line under it already said.
- `OverviewTab.svelte`: the "Right now" label is gone and the state pill sits beside the headline. A `.command-line`
  under the status line says what the headline's tool is running (and how many are running), in a line held empty, in
  place of the "In progress" block. "Workspace changes" is one 44 px row (`.change-summary`, no heading) under the pull
  request. The failure disclosure sits under the latest update in `.fails`, held empty while nothing has failed. All
  headings are one style.
- `PullCard.svelte`: the verdict row, the "Open pull request" link and the Details fold are gone; the card is the number
  and state, the title, the checks/review/conflicts row and "Full detail".
- `GitHubPane.svelte`: takes what only the fold held (Reviewers, Threads, Last push, Copy link) and takes `now`. The
  second link to GitHub at its top is gone; "Open pull request" at the bottom is the one way out.

**Why these and not more.** The Overview keeps every section at a fixed place when the agent or the pull request moves
on, and `session-workspace.e2e.mjs` measures it. So the two lines that replace blocks are held empty rather than
appearing. WhereCard's "Started" row stays: for a finished session it is the only place the start time is said.

**Checked.** `npm run check` (unit tests and svelte-check), `session-workspace.e2e.mjs` (rewritten where it opened the
fold: the same facts are asserted in the GitHub view), and the suites that open the panel: `sessions`, `sessions-phone`,
`calm-session`, `chat-usage`, `stage-follow`, `gaffer-progress`, `terminal-question`. Looked at light and dark at 1600 px
and the sheet at 390 px.

**At 300 px docked** (looked at, light and dark): the footer's freshness line stays on one line and the Session button
drops its word below 330 px of footer (a container query, so the phone sheet follows it too); the changes row says
"1 conflict" or "2 ahead · 1 behind", short enough that the count is never cut; and the GitHub view's two buttons take a
row each when they cannot share one.

**Not checked.** The unsupported (older reet) and locked-machine views by eye; their markup is unchanged apart from the
header.
