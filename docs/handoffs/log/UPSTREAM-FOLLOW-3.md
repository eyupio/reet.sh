## UPSTREAM-FOLLOW-3: the Codex chat now runs on the 2.x adapter, with a third approvals mode and a refusal for an older adapter (2026-12-06)

What changed.

- `CodexCandidate` needs `codex-acp` 2.6.0 or newer (the first 2.x release probed here) and its install hint names 2.13.0
  (`internal/acpagent/codex.go`, `web/src/lib/chatAdapter.ts`). By the adapter's source 2.x reports a prompt's usage for the
  whole prompt and answers a steer that finds no running turn as `promptRequired`; 1.13.1 counted only the last model request
  and started a turn itself.
- By the adapter's source, in 2.x the id `read-only` is a real read-only sandbox, and the 1.x behaviour is a new mode, `workspace-write`. A chat still
  starts in `read-only` and refuses to run unless the adapter confirms it (decision, below). A person may now move a live chat
  between `read-only`, `workspace-write` and `agent`; `agent-full-access` is still never offered. The browser says what each
  means: "Read only: asks before every change", "Ask before leaving the folder" and "Let Codex decide"
  (`AgentModeControl.svelte`, the Start dialog, the empty chat, `yoloWording.ts`, the session's decisions line).
- YOLO answers a Codex card in `read-only` and `workspace-write`, the two modes that ask the person, and in `agent` it still
  leaves a card that arrives to the person (`yoloAnswers` in `internal/terminalagent/chat.go`).
- An unstored conversation is read as the missing one from `-32002` with a message starting "Resource not found" or "Session
  not found", or from the `-32603` form measured on 1.13.1 and 2.6.0 (`noStoredConversation`).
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
`TestCodexRefusesAnAdapterBelowTwoSix`, `TestCodexRefusesAsUnstoredOnSessionNotFound` and `TestYoloAnswersInWorkspaceWrite`.

Not checked.

- Measured before this change, none of it re-run for it. Signed out (probe report, "Codex parity probes", 9 November): on 2.6.0 the
  adapter lists `read-only`, `workspace-write`, `agent` and `agent-full-access` and each reads back when set, and an unstored
  `session/load` answers `-32603` "no rollout found for thread id" (1.13.1 does the same). Against a loopback stand-in ("Codex
  lifecycle probes", 9 November, on 2.6.0 too): a stored conversation after one turn, an image turn that ended `end_turn`, the chosen
  model and effort reaching the provider, and a follow-up prompt on a loaded session. On 1.13.1 ("Codex gates, re-run", 1 November):
  `read-only` asks only to leave the sandbox and `agent` raises nothing. 2.13.0, the version the install hint names, has not been run
  at all.
- Only read, from the source of codex-acp 2.13.0: what each 2.x mode asks for (`read-only` as a real read-only sandbox,
  `workspace-write`), usage for the whole prompt, and a `-32002` "Session not found" that the source has for other session calls.
  No turn with tool calls, an approval, usage or a steer has been run on any 2.x adapter, and no signed-in or real-model turn on
  any adapter. RC-6, the open real-agent check, covers the modes 2.13.0 reports, what `read-only` and `workspace-write` ask for
  in a turn, the `session/load` error for an unknown id on 2.13.0, and usage on a turn with two tool calls against the Codex
  rollout's own total (ids in `docs/superpowers/plans/2026-12-05-agent-compatibility.md`).
- `promptRequired` (a steer that finds no running turn, answered once as a new prompt) has no real-agent check at all: it is only
  read from the 2.13.0 source and is not part of RC-6.
- Whether `outputTokens` already contains the reasoning tokens (`thoughtTokens`, which reet does not read) was not determined.
- A chat already running on a 1.x adapter keeps running; the version is checked again only when reet reopens it.
- A machine whose reet predates these modes lists no `workspace-write`, and its adapter may be 1.x, where `read-only` edits the
  workspace without asking. The browser now words that machine's `read-only` only as "Ask before leaving the sandbox" (in the
  mode control, the Start dialog, the empty chat and the YOLO line). It cannot tell 1.x from 2.x there, so it promises no more
  than both give. A descriptor that lists no modes at all (offline, capabilities not loaded) gets neither the 1.x nor the 2.x
  sentence in the Start dialog and the empty chat: each would be wrong on the other adapter.
