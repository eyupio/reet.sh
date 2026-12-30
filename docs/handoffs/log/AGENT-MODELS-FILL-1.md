## AGENT-MODELS-FILL-1: model lists are read when a machine connects (30 December 2026)

Why. After AGENT-MODELS-ALL-1 was deployed, `reet_list_crew_options` still answered no models for Claude Code, Cline and
Antigravity. It reads only what is stored, and only a page that shows models asked the machine.

What changed.

- `api/models.go`: `kickModels` fills the missing and old lists of a connected machine in the background, one agent at a
  time. It runs from `onPeerReady` and from `crewOptionsOn`, so MCP and `GET /api/v2/gaffer/crew-options` both start it.
- `currentMachineModels` shares one read of a list between callers (`singleflight`, from `golang.org/x/sync`, which was
  already required). A page opened while the lists fill waits for that read, where it would have been told "busy". The
  read runs on the server's context, so closing the page no longer ends it.

- A microVM is not read when it connects, only when something asks what it can run, so its job does not share its start
  with listing models.

Review. An independent review found, and tests now hold, two faults in the first version: an agent installed while the
lists filled was missed, and a read could store its answer after `Close`.

Kept as it was. `/api/v2/models` and `/api/v2/machines/{agentId}/models` need a signed-in browser and refuse API tokens;
a program reads models over MCP.

Not checked. A real machine: that needs this build deployed.
