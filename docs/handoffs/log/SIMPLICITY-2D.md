## SIMPLICITY-2D: Review the first-task journey and fix what it trips over (19 December 2026)

Stage 2D of [the roadmap](../../roadmap.md), after FIRST-TASK-2A, CARRY-TASK-2B and RETURN-2C. The journey was walked
with browser fixtures only, at 1440 and 390 in both themes: no machine (Start work says Add a machine or Open
Machines), a connected machine (the first-session guide lists its chat agents, or says none is installed, only
terminal agents are there, or a sign-in is missing), the read-only look, a useful task through Start an agent, saving
it for later or handing it to Factory, Waiting for you, Continue working with what each result means, and All session
history. From Home with a configured machine, a suggested task is about three presses: the task, Start an agent's project
(when the guide looked in the home folder), and Start. No observation of real people was made; checkpoint A stays open.

Fixed here:

- A work order pasted into Start an agent showed the refusal "Start the prompt with a word, not a dash." as well as the
  offer to review it in Factory. The offer now stands in for the refusal, and the prompt field is described by it.
- `first-session` and `work-order`, the suites that cover stage 2's guide and work-order hand-off, were in no CI list,
  so work-order had gone stale on `main` unseen. They are added to `web/tests/ci-terminal-ui.txt` and
  `web/tests/ci-gaffer-settings.txt`.

Left as they are, with the reason:

- **Navigation.** Nothing in the fixtures showed work being hard to find: Continue working, the planning board and All
  session history reach it, and finished rows now say what they mean. The roadmap asks for evidence from people
  before regrouping, so the fourth stage 2 item stays open.
- **"Gaffer" names the chat interface in Start an agent** (the Session choice and its hints), while every session list
  marks the same sessions "Chat". A new user meets "Gaffer" before they need it. Renaming it touches about 44 strings
  and test expectations across the web client, so it waits for the owner's decision.
- **Three prompt forms** (Start an agent, the planning composer and the launch bar) label the prompt differently
  ("Opening prompt", optional, against "Prompt", required) and resolve their own defaults. That belongs to stage 3's
  shared resolution, not to copy changes here.
- **A pasted work order** is recognised in Start an agent and the Factory dialog, not yet in the launch bar or the
  planning composer, and a backlog item cannot be sent to Factory.
- **The guide's look in a project** is sent with its folder only, so it is not listed under that project (stage 3).
- **Direct work has no evidence.** A direct session's turn ending reads Finished whatever the agent did; only Factory
  reviews a result (stage 4).

Checked: web build, Svelte checks, 156 unit test files, and the workbench, first-session and work-order browser suites.
No real agents, providers, machines or VMs; no microVM code was touched in stage 2.

Also carried here from the review of RETURN-2C: Home's Review it in Factory link now uses `deliveryHref`, so it opens the
delivery review (`review=1`) rather than only selecting the pipeline.
