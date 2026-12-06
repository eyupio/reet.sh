## SWITCH-STATES-1: switch warnings, desks refuse chats, interface marks, cut-short switches settle (2026-12-06)

Follow-up to the agent compatibility audit (`docs/research/agent-compatibility-audit.md`, findings SW-12, SW-14, SW-17
and SW-18), built after the audit's own pull request was merged. This entry is extended by the later commits on the
same branch; the last of them lists everything the branch changed.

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
  session id) before its replay, and on a link that attaches later before anything buffered (`flush`); the controller
  adopts the row in `Peer.Receive` order (`adoptLateChat`, the same rule the observation loop applies later) when no
  earlier observation of that session waits, so the replay finds its ring. A chat event for a session nobody announced
  is still dropped. Nothing is added to the wire and the controller follows the machine through its existing reconcile.
- **Usage claim.** A machine claims that it reports usage (`acpUsage`) only when its chats send both usage features,
  `acp-usage-v1` and `acp-usage-v2`.

Checked. Each change has a test seen to fail without it (the H4 fix round's tests were checked by deliberate breaks of
the code instead); the whole Go suite and the browser suites that list sessions or open the switch dialog passed on the
tree of each task.

Not checked. Nothing here ran against a real agent, a real tmux server stopped mid-switch, or a real reboot.
