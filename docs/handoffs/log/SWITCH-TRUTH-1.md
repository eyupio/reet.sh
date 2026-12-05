## SWITCH-TRUTH-1: a switch between Gaffer and the agent's TUI keeps the settings it can, refuses up front with the real reason, and says what it keeps and stops (5 December 2026)

The commits after `f5edfca` on this branch make the switch between a Gaffer chat and an agent's TUI
honest about settings and failure.

What changed.

- Agent mode: after a switch to Gaffer the agent mode is reset to the start mode, so a Cline chat no longer shows
  "Plan only" while it runs in act.
- A failed switch is rolled back without replaying the conversation into the transcript a second time.
- A YOLO session is refused up front when the machine's YOLO is off, before either interface is stopped.
- A chat that is turned off is named as the cause of a refusal, and a running chat can always leave for its TUI.
- Effort is carried across a switch, behind the new wire feature `session-mode-effort-v1`. A peer that has not
  negotiated it is sent nothing new.
- The adapter's "default" model is not handed to the TUI. A switch to the TUI is refused before a chat has a finished
  turn (every agent but OpenCode stores its conversation at the first finished turn). Two limits are accepted and
  written in the `shortcut:` comment at the rule in `internal/terminalbroker/session_mode.go`: a restart during a turn
  that then fails forgets earlier finished turns, so that chat is refused until its next turn finishes; and a
  first-turn failure is let through after a restart. Keep a stored marker if either bites.
- Continue with history is offered to a chat that ended in its TUI, and the queue worker restarts on a switch back.
- Copy (this task): the dialog to Gaffer no longer says a Gaffer session ends if reet restarts, and says Gaffer opens
  on the row's model and that a model chosen in the TUI is not kept. The dialog for a Factory worker says the Factory
  stops following until the pipeline is resumed. The header reason names its cause. Any agent but OpenCode: "{Agent} has no shared terminal view". OpenCode: "Update
  reet on the machine to use the shared terminal view" when the machine lacks the capability, "The shared terminal view
  opens only while the session is running and its machine is connected" when it is not running or not connected (or is
  a terminal session), and "The shared terminal view needs OpenCode 1.19.5 on the machine" when the machine answers
  unavailable with no reason. The trust refusal reads "This
  folder has agent plugins. Start only in a folder you trust." in both places that send it.

Why. The audit (AGENT-COMPAT-AUDIT-1) found that a switch dropped or staled settings, replayed history, lost sessions
on a refused YOLO switch, and gave one sentence for several different causes.

What was checked. Go tests of `internal/terminalbroker` and `internal/api` for the switch, native view, mode and trust
paths, `go build` and `go vet`, `npm run check`, and `web/tests/sessions.e2e.mjs` and `chat-controls.e2e.mjs` against
a built UI. The switch dialog was looked at in light and dark, at 390 px and on desktop.

Not checked.

- The real-agent checks RC-1 to RC-4 of `docs/superpowers/plans/2026-12-05-agent-compatibility.md` have not been run
  by a person: whether `claude --resume` shows a chat's turns and keeps a TUI turn, whether Cline and Antigravity keep
  their conversation id, and what `claude --model default` does.
- The adoption paths (`adoptLateChat`, `adoptSessionMode`) do not start the queue worker, so a chat adopted that way
  has no queue worker until it is next switched.
