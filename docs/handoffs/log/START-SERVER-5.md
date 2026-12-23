## START-SERVER-5: A chat that is still starting takes messages (23 December 2026)

Follows [START-SERVER-4](START-SERVER-4.md), from the same [plan](../../superpowers/plans/2026-12-23-server-start.md), task 8.
Server only: no page uses it yet, and nothing under `web/src` changed.

What changed.

- `POST …/starts/{id}/messages` with an `id` and a `text` takes a message for a chat that is starting, or that asks its
  person something. The server holds up to ten for one start.
- Once the agent is there they go into the chat's own queue, in order, after the opening prompt. Only when none is left
  does the start say that it has started.
- Try again carries them to the new start. One that the queue refuses is shown as `failed`, and does not hold back the next.

Worth knowing.

- A message is taken, or refused with 409 `start_ended`, under the lock that the start becomes `started` under. So none
  falls between the two. That answer carries the start under `start`, whose session says where to send the message instead.
- The same id again is the same message, whatever became of the start since.
- A start with a refused message can be read for a day, not ten minutes, so that its person can be told.
- A server that closes while it sends puts the rest straight into the chat's queue, which is in the database. One that
  closes before the agent is there takes them with it, as it does the start.
- With messages held, a start can say `starting` for some 15 seconds after its agent runs, if the machine goes silent then.
- For the page (part 3): a `failed` message is sent again through the session's queue route, not the start's. A machine
  whose reet is too old for a chat queue refuses each of them.
- Not checked on a real machine or microVM; the tests use the fixtures.
