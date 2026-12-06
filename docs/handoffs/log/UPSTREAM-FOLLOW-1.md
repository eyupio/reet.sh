## UPSTREAM-FOLLOW-1: a Claude chat is asked to use the asking mode, OpenCode 1.19.6 gets the shared terminal view, and Cline and Copilot are told not to update or report (2026-12-05)

The commits f31e196, fca8998 and the one after fca8998 ("Set the update and telemetry opt-outs Cline and Copilot
offer") follow changes in the agents reet launches.

What changed.

- A Claude chat is switched to the asking mode `default` when the adapter starts in another mode, and is refused unless
  the adapter confirms the switch (f31e196).
- The shared terminal view is offered on OpenCode 1.19.6 as well as 1.19.5. The acceptance workflow runs once per
  version, and the 1.19.6 pins were matched to the integrity the registry publishes (fca8998).
  The reason shown when the view is not available now names both versions.
- Cline's chat starts with `CLINE_TELEMETRY_DISABLED=1` and `CLINE_NO_AUTO_UPDATE=1`, set by reet after the inherited
  environment is filtered, so they reach the process. Copilot's terminal launches always carry `--no-auto-update`, with
  and without YOLO. Copilot has no resume arguments, so there is no resume launch. The captured help names the flag
  and shows it takes no value. The test that stopped Copilot gaining any safe argument now allows that one.

Why. Upstream agents changed their defaults, and each should run the version that was measured and send nothing the
person did not choose.

What was checked. `go test ./internal/terminalhost ./internal/acpagent`, including `TestClineChatSetsItsOptOuts`, which
reads the environment the fake Cline process is started with, and the Copilot launch rows.

Not built. These wait for the owner's decisions: moving the Codex chat to the 2.x adapter, the higher terminal effort
levels, and Claude Code's `--permission-mode default`. The captured help files were not refreshed, because that needs a
person to run the current agents.

Not checked.

- No real agent was run. RC-5 (which mode the real Claude adapter reports, and whether a switch reads back) and RC-11
  (whether a fresh Claude Code launch is already in the asking mode) are open. RC-10 is the workflow's 1.19.6 job on this
  pull request, not yet seen. The check ids are in `docs/superpowers/plans/2026-12-05-agent-compatibility.md`.
- That Cline honours the two variables was not run against a real Cline.
