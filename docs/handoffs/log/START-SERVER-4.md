## START-SERVER-4: A start the server carries holds its images until its agent has them (23 December 2026)

Follows [START-SERVER-3](START-SERVER-3.md), from the same [plan](../../superpowers/plans/2026-12-23-server-start.md), task 7.
Server only: no page uses it yet, and nothing under `web/src` changed.

What changed.

- The browser sends a start's images first (`PUT …/starts/{id}/images/{n}`), then posts the start with how many there are.
  A `GET` of the same path reads one back.
- They wait in `start-images` beside the database, go to the machine just before the agent starts, and are deleted once
  the session has started. A start that is stopped, dismissed or let go of takes them along; a failed one keeps them for
  Try again, which moves them to the new start. A set that no start took goes after an hour.
- One start holds 50 MiB and an account 200 MiB. When an account is full, the oldest failed starts give up theirs, and
  then say `images_gone` instead of offering Try again.

Worth knowing.

- They are plain files, 0600 in a folder of 0700, and in no backup. `api.New` empties the folder.
- A start that may have an agent already (`uncertain`) never gives up its images for room.
- What ends or drops a start in `session_starts.go` gives the lock back with `r.unlock()`: that deletes the files, after
  the lock is let go of. The images' lock is taken first, then the registry's.
- For the page (part 3): one account may upload 20 images a minute, two at once, and gets 429 past that.
- A second `reet serve` on one data directory empties the first one's folder before it finds the port taken.
- A machine takes two uploads at once. A start that finds it busy fails and can be tried again; nothing waits for a turn.
- Not checked on a real machine or microVM; the tests use the fixtures.
