## START-SERVER-1: The server can carry a whole start from the browser (23 December 2026)

Part 2 of [the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md), from
[its plan](../../superpowers/plans/2026-12-23-server-start.md). Server only: no page uses it yet, and nothing under
`web/src` changed. In progress: this entry covers the plan's tasks 1 to 4 and grows with the rest.

What changed.

- `terminal_create.go`: what `POST /terminal/sessions` does after decoding is one function, which the route and a start
  both call, so both refuse in the same words. The broker's checks before a reservation can be asked on their own
  (`CheckLaunch`, `CheckCreate`).
- `POST` and `GET /api/v2/terminal/starts`: the browser hands over a whole start and reads it back as steps, each with
  when it began and ended (`start_steps.go`, `start_routes.go`). The session listing also answers `starts`: the
  account's unfinished and failed ones, without their prompts.
- `POST …/starts/{id}/stop` (`start_end.go`): stops a start at any step before its session is asked for, and removes the
  microVM it made. The VM stays, and is named, when a session was ever started in it, when a Factory outcome or another
  start uses it, or when somebody added or kept a project in it.

Worth knowing.

- A start's id is 32 lower-case hexadecimal characters. A browser's `crypto.randomUUID()` has hyphens and is refused.
- A time the server does not know is left out of a step. A machine says its launch stages only as they come, so one that
  says none leaves the Code step running until it answers.
- Whether a stop is in time is decided once, under the registry's lock, against `beginLaunch`.
- The listing leaves out stopped starts, so what a stop left behind is said by `GET …/starts/{id}` only, for ten
  minutes. The page in part 3 must show it.
