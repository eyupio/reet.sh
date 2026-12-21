## START-PROMPT-EARLY-1: the opening prompt and YOLO before the right-hand configuration (21 December 2026)

Why. The Start an agent screen's opening prompt was disabled until a machine and an agent had been chosen on the
right, and YOLO could not be picked without them. A person opening the screen from Home's New session with nothing
preselected had to configure the screen before writing their prompt or choosing YOLO.

What changed.

- `web/src/lib/StartAgentDialog.svelte`: the opening prompt textarea is enabled whenever the dialog is not locked,
  so text can be typed before the project, machine or agent is chosen. Its byte counter and validation still apply
  once an agent is named.
- YOLO can be selected before a machine and agent exist. It stays selected as a pending choice without opening the
  confirmation dialog; when both are named and the account, machine and agent gates pass, the existing confirmation
  opens automatically. Confirming sets YOLO for the start, and cancelling returns to Ask me. An invalid machine,
  agent or account still clears the pending choice with the reason, and Start asks for the same confirmation if
  pressed before the automatic one opens.
- `docs/start-agent-session.md`: notes that the opening prompt and Approvals can be chosen before the right-hand
  configuration.

Tests. Added a `start-agent.e2e.mjs` case that opens Start an agent with no machine, types the opening prompt and
picks YOLO, confirms it after choosing a project and machine, and checks that Start sends both the prompt and
`yolo: true`. Ran `npm run check`, `npm run build` and `start-agent.e2e.mjs`.

Not checked. No live machine, physical phone or manual screen-reader pass; the dialog's keyboard radio group was
not separately driven.
