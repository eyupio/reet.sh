## START-IN-SESSION-DESIGN-1: a design for starting straight into the session, with its steps shown (23 December 2026)

Why. Starting in a new reet microVM takes a minute or more, and the person watches a greyed-out form with one changing
line of text. They asked for a clearer, more professional wait for an agent, a Factory outcome and a terminal, and chose
one of three mock-ups: Start opens the session's own page at once, and its steps report there.

What changed. Only [the design](../../superpowers/specs/2026-12-23-starting-a-session-design.md). No product code.

What the reading found, which the design turns on:

- The browser carries an agent's or a terminal's start, so closing the page during a clone means nothing starts.
- The server's own start (`internal/api/session_starts.go`) makes only chats that ask for approvals. It is widened, not
  copied.
- The start form says the agent "asks before it edits a file or runs a command" even with YOLO chosen
  (`launchSentence`). The first part of the work puts that right.

- The agent form trusts a folder's plugins without asking for OpenCode and Google Antigravity, where the launch bar and
  the Factory ask. The design gives the form the same tick box.
- The clean-up counts only sessions and outcomes as using a VM, so a start that waits for an answer must count too.

A second reader checked the document against the code and raised nine points. All were settled in the document and are
marked there as the author's calls.

Not checked. Nothing was built, so nothing was run. The mock-ups are the person's own and are not in the repository.

Next. The person approves the document or changes it. Then a plan for its first part, the form.
