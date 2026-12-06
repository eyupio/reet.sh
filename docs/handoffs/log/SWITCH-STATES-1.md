## SWITCH-STATES-1: switches settle and say what stops, presets reach every start, agents keep one name (2026-12-06)

Follow-up to the agent compatibility audit (`docs/research/agent-compatibility-audit.md`, findings SW-12, SW-14, SW-17
and SW-18, then PRE-7, PRE-8 and PRE-16 (presets) and PAR-8, PRE-11, PRE-12 and PRE-13 (lists and names)), built after
the audit's own pull request was merged, under the plan `docs/superpowers/plans/2026-12-05-agent-compatibility.md`.

What changed.

- **Held background work (SW-12).** A chat's agent can end its turn with work still running (a tool call it never
  reported finished). Switching that chat to its terminal stops that work. The switch dialog now says so from the count
  the browser already holds ("3 tasks the agent started in the background are still running, and will stop.", "1 task
  ... is still running, and will stop.", and a count-less sentence while only the list row knows). Nothing refuses the
  switch: a first version refused it for up to 30 minutes, which blocked a person who accepted the loss, and the review
  reversed it. No wire field was added.
- **Desks (SW-14).** A desk cannot show a chat. Saving a desk that newly adds a chat session answers 409
  `desk_session_chat` (`internal/api/desks.go`); a desk that already holds one still saves. A pane whose session became
  a chat says "<Agent> is a chat now." with "Open the chat" and "Close pane" instead of offering an attach that cannot
  work.
- **Which interface (SW-17).** One mark, "Chat" or "Terminal" (`web/src/lib/sessions/InterfaceMark.svelte`), beside a
  session's name in the Sessions list, the sidebar, Home's Continue working, the planning board, the hover card and the
  resume list. A plain shell has none. The tabs and the 64 px rail are too narrow for it.
- **A cut-short switch (SW-18).** The connector marks a switch in its own restart record (`structured-chats.json`, the
  field `swapping`, "terminal" or "chat" for the target) before it stops either side, and a failed write refuses the
  switch before anything is stopped (422 `acp_unavailable` with the reason). On the next start `settleSwap` runs for
  every marked record before the other chats reopen one by one, and decides from what tmux shows: a terminal that runs
  stays and the chat record goes; with no terminal, or an ended one, the chat opens. While tmux does not answer it asks
  every 500 ms for as long as the connector runs, keeping the session as it was: the controller retries an end until
  then (`retryEnd`), and a new switch is refused as busy (409 `session_mode_busy`). When the terminal registry cannot be
  opened, listed or cleaned it asks for up to 60 s, then leaves the record marked for the next start, three starts in
  all. Only proof that no terminal can run (terminal never set up, or no tmux binary and no tmux server socket) opens
  the chat without asking tmux. A chat opened from the TUI is announced (`SessionChanged` running, with its agent
  session id) before its replay, and on a link that attaches later before anything buffered and before the link goes
  live (`flush`); the controller adopts the row in `Peer.Receive` order (`adoptLateChat`, the same rule the observation
  loop applies later) when no earlier observation of that session waits, so the replay finds its ring. A chat event for
  a session nobody announced is still dropped. While hidden, a swap to the TUI is reported as the chat it was; when the
  settle keeps the TUI the connector reports it running with no agent session id, and the controller makes a chat row
  whose machine reports that a terminal (`adoptLateTerminal`, the rule the reconcile already applies). A report the
  controller read before its own switch of the session was answered changes nothing afterwards (`fence`, per connection
  and in memory), so a TUI's last activity report cannot turn a chat just switched to back into a terminal, nor a chat's
  earlier announcement turn a terminal just switched to back into a chat. A reconcile read before the hide ended but
  handled after the TUI's report can still show the session as a chat; an idle TUI sends no further report, so that can
  last until the machine reconnects. Nothing is added to the wire and the controller follows the machine through its
  existing reconcile.
- **A saved prompt's agent, model and effort (PRE-7).** The launch bar and the backlog composer now apply them as the
  Start dialog did, through the shared helpers `suggestedAgent` and `suggestedOptions` in
  `web/src/lib/terminal/prompts.ts`: only what the person has not chosen, and an effort only where the agent offers it.
  A restored backlog draft counts as all chosen. A Factory stage and an MCP start carry their own prompt text and read
  no saved prompt.
- **A thinking level the chat cannot take (PRE-8).** The Start dialog and the launch bar set it aside when they open in
  Gaffer and put it back on the switch to the terminal, unless the person chose another meanwhile (`holdEffort`,
  `web/src/lib/agentLaunch.ts`). The bar holds only a level it showed; a project default blanked on opening is not held.
- **Starred defaults on the server (PRE-16).** One rule, `launchDefaults` in `internal/gaffer/outcome_defaults.go`,
  fills a Factory stage that names no model with the favourite starred for its agent, and the effort saved beside it
  only where the machine's last report lists it as a thinking level (`reportedEffort`). It runs when a plan is made, a
  pipeline is added, a stage is changed or added (`SetPipelineStage`, `AddPipelineStage`, so MCP
  `reet_set_pipeline_stage` too), on crew moves and send-back (`launchDefaults.crew`) and for backups. A model or effort
  the stage names wins. The MCP argument texts, the Factory contract skill and `docs/factory.md`, `docs/gaffer-ai.md`
  and `docs/agent-models.md` say so.
- **One name per agent (PAR-8).** The library's Antigravity agent definition is stored as `antigravity`; `agy` is still
  accepted on save, stored rows are migrated, and a replayed pre-upgrade request sent as `agy` gets its receipt. Cursor
  is called "Cursor Agent", as the launch table names it, in the inventory, skill reach, support matrix, web labels and
  three docs (`TestCursorHasOneNameEverywhere`).
- **Model lists (PRE-11, PRE-12).** One sentence where a machine cannot list an agent's models ("reet can’t read this
  agent’s models; showing suggestions."), and `fable` is suggested for Claude Code, from the captured help. PRE-11 is
  not changed: each static effort list already equals the union of the measured per-model lists, and the live list
  follows the model. `gpt-5-codex` stays: no measured source says it is gone.
- **A Cline terminal session on a chosen source (PRE-13).** The launch's `provider` rides a terminal create behind the
  new feature `terminal-provider-v1` (`--provider <id>`); the Start dialog offers Source for Cline's TUI, opening on the
  saved default. An older machine refuses with "Update reet on that machine to use that option." The launch bar and the
  backlog composer stay without a source for a terminal start, and a resume carries none.
- **Usage claim.** A machine claims that it reports usage (`acpUsage`) only when its chats send both usage features,
  `acp-usage-v1` and `acp-usage-v2`.

Checked. Each change has a test seen to fail without it (the H4 fix round's tests were checked by deliberate breaks of
the code instead); the whole Go suite and the browser suites that list sessions or open the switch dialog passed on the
tree of each task.

Not checked. Nothing here ran against a real agent, a real tmux server stopped mid-switch, or a real reboot. Still open
for the owner: the real-agent checks RC-1 to RC-13 of the plan, and whether the Cline TUI's `--provider` accepts `cline`
and `cline-pass`.

Limits, on purpose or for later.

- Outcomes already in flight keep the model and effort they had: the fill runs only when a plan is made or a stage
  changes. An outcome planned before the upgrade whose tier's crew names no model does not move up a tier on send-back
  while a default is starred, and neither does a stage whose starred default (or the machine's listed efforts) changed
  since it was planned.
- The server fills a starred effort for an OpenCode chat when the machine lists it; the browser never preselects one for
  OpenCode.
- Where a default is starred there is no way left to ask for the agent's own model or effort. A machine that describes
  no agent options gets the model but no effort. For Cline with a saved source, the omitted-model text does not hold for
  MCP `reet_set_pipeline_stage`.
- The setup adapter "Cursor Agent" detects the `cursor` command, `~/.cursor` and `.cursorrules`, while the launch
  table's Cursor Agent is the `cursor-agent` binary: one name covers two things (owner to decide). A replay of a
  pre-upgrade `agy` request sent as `antigravity` still conflicts.
- Not built on purpose: D8, F3, F4 and F5, and the Claude Code part of E5 (each needs a real agent, or the owner chose
  cost only). Still to do in a follow-up pull request: H7 (RUN-7, UP-6, UP-7) and H8 (PAR-7).
