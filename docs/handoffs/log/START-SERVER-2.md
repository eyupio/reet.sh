## START-SERVER-2: A start the server carries asks before it goes on without something (23 December 2026)

Follows [START-SERVER-1](START-SERVER-1.md), from the same [plan](../../superpowers/plans/2026-12-23-server-start.md).
Server only: no page uses it yet, and nothing under `web/src` changed. In progress: this entry covers the plan's task 5
and grows with the rest.

What changed.

- A browser's start of an agent in a microVM pauses when the VM had none of the library's skills, or cannot take YOLO.
  `POST …/starts/{id}/answer` has it go on without them. Nobody answering for two hours fails the start; the VM stays for
  the ordinary clean-up.
- A VM that lacks the agent, or that would refuse the session whatever the answer, fails the start with that reason and
  no question.
- The clean-up counts a start that has not ended as use of its VM, so a VM somebody still has to answer about stays.
- An agent in an empty VM is refused: an empty one is for a plain terminal.

Worth knowing.

- Starts from MCP, Gaffer and `reet agent session start` never pause, and their answers are unchanged.
- Whatever ends a pause (an answer, a stop, the time, the server closing) is decided once, in `sessionStarts.update`,
  which is also what wakes the runner.
- Destroy and Remove from reet of a VM that holds a copied folder now refuse while a start is under way in it. They still
  say "End its session first"; part 3 has the page to say it better.
