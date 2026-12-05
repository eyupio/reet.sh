## LIVE-CONTROLS-KEPT-1: a Cline chat keeps its source across reopening, and the model, effort and source controls tell the truth (5 December 2026)

The commits after `5c697bc` on this branch (leaving out the one that skips the web table check, which belongs to
PRESET-PARITY-1) keep what a person changes while a chat runs, and say plainly where a control could not do it.

What changed.

- A Cline chat's source (its provider) is kept on the session row (new column `provider`). It is recorded at create and
  whenever the chat's controls report it, and carried on reattach, connector restart, Continue and a switch back to the
  chat. This is behind the new wire feature `acp-provider-keep-v1`: a peer that has not negotiated it is sent nothing
  new, and a connector refuses a source that arrives without it.
- When a chat is reopened and Cline will not switch back to the kept source, the chat reopens on the source Cline has
  and the kept model is not applied. The chat shows "Cline did not switch back to the source this chat used, so it
  reopened on the source Cline has." A fresh start still refuses a source Cline will not use.
- A late answer to a switch now restores the chat before its mode is reset. A test caught a row that was a chat with no
  chat behind it for a moment.
- A setting change that failed clears only the control it named, and nothing when the request never left the
  controller. A lost source change clears the stored source and model.
- The connector's restart record follows a model, effort or source the agent changed by itself, ignores a value that
  fails validation, and is not rewritten when nothing changed.
- This task: a Gaffer start for an agent with no chat (Copilot) now answers 422, code `no_chat_for_tool`, "GitHub
  Copilot has no Gaffer chat. Start it in its TUI." instead of asking for a reet update. The check sits before launch
  validation, which would otherwise have called the request malformed. The model label for the adapter's own default
  (`default`) reads "Agent default" wherever a model is shown as text (`modelLabel` in `web/src/lib/models.ts`): the
  session card, row, header and hover card, the sidebar tooltip, the prompt dialog, the board's cards and Model filter,
  the in-flight list, the run view, the Usage page, the switch dialog and the chat's model control. A search for "agent
  default" finds such a session. What is sent to the server, stored or used as a key is unchanged. Left as the raw
  value on purpose: the Gaffer outcome words in `gafferOutcome.ts` (a self-contained module that its tests load
  alone), the saved-prompt suggestion line and the Activity wording for starring a model, which print what a person
  typed.

Why. The audit found a Cline chat that came back on a different source from the one it was started on, controls that
cleared more than they had changed, a restart that forgot a change the agent made itself, and a refusal that sent a
person to update reet for an agent that simply has no chat.

What was checked. `go build`, `go vet`, `go test` of `internal/terminalbroker` and `internal/api`, and `npm run check`
in `web/`. New tests: `TestStructuredCreateForAnAgentWithNoChatSaysSo`, the Copilot case in `TestLaunchRefusalSentences`
and a web test that `default` reads "Agent default".

Not done.

- Antigravity reattach (`Reattach: true`) waits for a check on a real Antigravity install, so
  `internal/acpagent/antigravity.go` is unchanged.

Not checked.

- No real agent was run for any of this.
- Whether Cline's source is per chat or shared by every Cline chat on a machine is not known. If it is shared,
  reopening one chat on its kept source also moves the others.
- Options an agent declares but reet cannot control are left as they are.
