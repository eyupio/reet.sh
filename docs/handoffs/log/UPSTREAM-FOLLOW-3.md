## UPSTREAM-FOLLOW-3: the Codex chat now runs on the 2.x adapter, with a third approvals mode and a refusal for an older adapter (2026-12-06)

What changed.

- `CodexCandidate` needs `codex-acp` 2.6.0 or newer (the first 2.x release probed here) and its install hint names 2.13.0
  (`internal/acpagent/codex.go`, `web/src/lib/chatAdapter.ts`). By the adapter's source 2.x reports a prompt's usage for the
  whole prompt and answers a steer that finds no running turn as `promptRequired`; 1.13.1 counted only the last model request
  and started a turn itself.
- In 2.x the id `read-only` is a real read-only sandbox, and the 1.x behaviour is a new mode, `workspace-write`. A chat still
  starts in `read-only` and refuses to run unless the adapter confirms it (decision, below). A person may now move a live chat
  between `read-only`, `workspace-write` and `agent`; `agent-full-access` is still never offered. The browser says what each
  means: "Read only: asks before every change", "Ask before leaving the folder" and "Let Codex decide"
  (`AgentModeControl.svelte`, the Start dialog, the empty chat, `yoloWording.ts`, the session's decisions line).
- YOLO answers a Codex card in `read-only` and `workspace-write`, the two modes that ask the person, and in `agent` it still
  leaves a card that arrives to the person (`yoloAnswers` in `internal/terminalagent/chat.go`).
- An unstored conversation is read as the missing one from `-32002` with a message starting "Resource not found" or "Session
  not found", or from the 1.x `-32603` form (`noStoredConversation`).
- A start on an adapter below the floor is refused with the version found, the version needed and the install command
  (`Spec.UpdateHint`, `VersionError.Hint`). The descriptor still reports such a machine as available, because reet does not
  run an adapter to read its version before a start, so this refusal is the only place the person is told.
- The usage reader (`usage.go`) is unchanged: it reads the prompt result once per prompt, so a turn with two tool calls is one
  figure for the whole prompt on 2.x. The fixtures that said 1.13.1 now say 2.6.0 or 2.13.0.
- No wire field or feature name was added. The new mode names are values of the existing `modes` list of an agent
  descriptor, which every peer checks only by shape (`ValidAgentMode`), and a controller opens a chat in the first mode the
  descriptor lists, which is still `read-only`. A machine on the old adapter never lists `workspace-write`; a browser older
  than this change shows the new mode under its raw id.

Why. The adapter's current major changed what `read-only` means and the repository was pinned to the old one, so the chat
described a sandbox it no longer had, undercounted every turn with a tool call and could not tell a steer from a new turn.

Decision. The owner chose to keep starting every chat in `read-only` (Decision 1 of the compatibility plan). On 2.x that asks
before every file edit, where it asked only to leave the workspace on 1.x. Starting in `workspace-write` would change only
`StartMode` and `RequireMode` in `internal/acpagent/codex.go`.

What was checked. `go test ./internal/acpagent ./internal/terminalagent ./internal/agenthealth ./internal/terminalproto
./internal/api` (and the packages whose fixtures changed), `npm run check` in `web/`, and `web/tests/chat-codex.e2e.mjs`,
`start-agent.e2e.mjs` and `control.e2e.mjs`. The new tests are `TestCodexOffersWorkspaceWriteAsAChoice`,
`TestCodexRefusesAnAdapterBelowTwoSix`, `TestCodexStartsAfreshOnSessionNotFound` and `TestYoloAnswersInWorkspaceWrite`.

Not checked.

- No real adapter was run. Everything said about 2.x (what each mode asks for, usage, steering, the error for an unknown
  session) was read from the source of codex-acp 2.13.0 and is written as such in the profile's comment. RC-6 is open: the
  modes the adapter reports, what `read-only` and `workspace-write` ask for, the `session/load` error for an unknown id, and
  usage on a turn with two tool calls against the Codex rollout's own total. The check ids are in
  `docs/superpowers/plans/2026-12-05-agent-compatibility.md`.
- Whether `outputTokens` already contains the reasoning tokens (`thoughtTokens`, which reet does not read) was not determined.
- A chat already running on a 1.x adapter keeps running; the version is checked again only when reet reopens it.
- A machine whose reet and adapter are both still old, behind a controller with this change, is shown the 2.x wording for
  `read-only` ("asks before every change") over a 1.x adapter, where that mode edits the workspace without asking. The
  wording is the stricter of the two, and the adapter's version is not sent to the browser, so it cannot tell them apart.
