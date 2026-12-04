## WORKER-ENDED-1: a message to an ended session names the cause (4 December 2026)

Why. Over MCP, `reet_send_worker_message` to a session the connection had been granted messaging on, but which had ended,
returned a blocked receipt saying "The worker channel is unavailable or unsupported." (seen on dev.reet.sh with two ended
sessions). The Session access dialog already says "This session has ended, so it cannot take a message." for the same
condition, so the person had one explanation in the browser and a misleading one from the tool.

What changed.

- `Service.WorkerMessage` (`internal/gaffer/worker_messages.go`): when the probe of the session's chat fails, it reads the
  session's state, and for `ended` or `exited` the blocked receipt's note is `sessionEnded` plus "No instruction was
  queued." Any other state, or a failed read, keeps the old note. The state stays `blocked`, nothing is queued and the
  receipt is kept like any other, so a repeat of the request ID reads it back.
- That function is the only place that builds the note: the MCP tool, the Gaffer chat tool and a person's message to a
  pipeline's agent (`TellPipelineAgent`) all go through it, so all three say it.
- `exited` is included because the session pickers call it "ended" (`sessionChoiceLabel`). `lost` and `end_requested` keep
  the old note, as the picker names them differently.
- `docs/mcp.md` lists an ended session among the causes of a blocked receipt.

Checked.

- `TestAnEndedSessionIsNamedWhenItCannotTakeAMessage` (ended, exited, lost, running with the channel down, running with
  it up) failed on the ended and exited rows with the old note, and passes. `TestMCPWorkerMessageToAnEndedSessionSaysSo`
  does the same through the `/mcp` tool and also checks a running session's note is unchanged.
- `TestTheEndedSessionSentenceMatchesTheDialog` fails if `SessionAccess.svelte` stops saying `sessionEnded`, since the
  dialog's copy is TypeScript and cannot share the Go constant.

Not checked.

- Not tried against dev.reet.sh after the change.
- The ended state is read only after a failed probe, so an ended session whose probe somehow succeeded would still be
  queued to, as before.
