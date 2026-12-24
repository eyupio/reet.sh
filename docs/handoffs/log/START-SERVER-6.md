## START-SERVER-6: The start that the server carries, reviewed and described (23 December 2026)

Follows [START-SERVER-5](START-SERVER-5.md), from the same [plan](../../superpowers/plans/2026-12-23-server-start.md), task 9, its last.
Server only: no page uses it yet, and nothing under `web/src` changed. Everything about it is in
[terminal-launch.md](../../terminal-launch.md#starts-the-server-carries).

What changed, after a review of the whole of part 2 and a run of a real server with a real machine process.

- A start names its session from the moment it is asked for, so also while it is `uncertain`. A page can show the two as one.
- `endedAt` says when a start ended. A started start that holds a refused message is in the listing.
- The steps of a chat in a folder that is there are right: the machine names no stages of a chat, so the code is done once the
  chat is asked for.
- A start that fails says so with a code and a person's sentence, also where the create route answers with only a status. The
  create route, the clone route, MCP, Gaffer and the command answer as before.
- Deleting an account stops its starts, waits up to 15 seconds for the microVMs they made to go, and drops what is held for it.

Worth knowing.

- The run: nine checks passed, with never two agents, among them eight posts of one id at once, a machine killed as its agent
  started and a server restarted in the middle. The agent's program, `gh`, GitHub and the relay were stand-ins. The last
  changes were made after it and are covered by tests only.
- To run a server and a machine by hand on one computer: build with a version other than `dev`, or the machine is updated in
  place to the published `dev` build, and give the server a relay map that is HTTPS.
- Not checked anywhere: a real microVM (the skills step, the pauses, YOLO, Stop's removal), a real agent's program, real GitHub.

For part 3, the page.

- Ids of starts are 32 lower-case hex digits.
- After a stopped clone, or while a session of the same repository runs, a new start of it is refused with `project_exists`. The
  page reads the projects again then, and posts the project.
- A stopped start is not listed: its own page shows the sentence about a microVM or clone left behind.
- 404 `start_not_held` cannot tell a server that restarted from a start dismissed, expired or tried again elsewhere. Say "reet
  restarted" only of a start seen running moments ago.
- An `uncertain` start gets words of its own, and no "Change the setup" without a warning: that can make a second agent. Try again
  that finds nothing running fails, and the next press starts one.
- `canRetry` is also true where trying again cannot help (`acp_trust_required`, `tool_not_installed`, `prompt_too_long`, YOLO not
  allowed): lead to "Change the setup" by `code`. A start that needs trust is posted anew.
- "Change the setup" in a kept VM: post `where: "machine"` with `vm.agentId` and `projectId`, send images and held messages again
  under the new id, and dismiss the old start. Stop on the new one does not remove the VM; the clean-up does.
- Images: 20 uploads a minute and two at once for an account, so pace them, and word 429 and `images_full`.
- A failed message goes again through the session's queue route under the same id. `start_ended` carries the start under `start`.
- A retry that loses to another gets 409 `retry_unavailable` or 404 `start_not_held`.
- First commit: move the registry of `session_starts.go` to a file of its own, unchanged.
