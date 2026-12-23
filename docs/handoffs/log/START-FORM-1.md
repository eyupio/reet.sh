## START-FORM-1: Start an agent shows what Start will do, and says one true thing about approvals (23 December 2026)

Part 1 of [the design for starting a session](../../superpowers/specs/2026-12-23-starting-a-session-design.md), from
[its plan](../../superpowers/plans/2026-12-23-start-form.md). Browser only: no route, request body or Go file changed.

What changed.

- `StartAgentDialog.svelte`: the prompt, approvals and trust on the left; **Where it works** and **Who does it** on the
  right, one choice to a row. `StartPlan.svelte` draws the steps in the pinned footer, from `startPlan` in
  `agentLaunch.ts`. It replaces `launchSentence`.
- Approvals has one line, from `approvalsLine` in `launch/yoloWording.ts`. The form used to say the agent "asks before it
  edits a file" with YOLO on. Codex has its own words: in "Let Codex decide" a request it raises is left to the person,
  and its terminal on YOLO has no sandbox.
- An OpenCode or Google Antigravity chat needs **I trust this folder** ticked. The form used to send `trust` without
  asking. The tick is held for the machine, agent, project, folder, repository and Runs choice it was given for, and
  goes with the code into the VM or clone the same press makes. The YOLO yes is now dropped by Runs too: it used to
  survive a switch from a new microVM to the machine itself.
- The steps a press was made on stay while that start runs, except the agent, which the project or the VM may change. A
  held request keeps its steps, approvals and trust as they were asked for, whatever the machine offers since.
- `.segmented` in `app.css` is the one look for a short radio choice. `RunsChoice` uses it, so the Factory, the launch
  bar, the composer and plain terminals got the same look.

Worth knowing.

- LAUNCH-FIT-1's rule holds: at 1440x780 every ordinary state fits with nothing to scroll. One choice to a row cost up to
  167 px. It came back from notes that repeated the plan, an effort note shown only when an effort is chosen or cannot
  be, and tighter rows in a window 860 px high or less. `vm-start.e2e.mjs` now holds the OpenCode chat, the tallest
  form, to it as well.
- "Starts in <folder>." is gone: the Code step names the folder.
- A chat in a saved repository also gets a worktree of its own: the controller adds it (`isolateWorktree`). So the plan
  says "New worktree" for a chat too.
- The Skills step says "As set for <host>", not that skills will arrive: a VM takes its host's skill mode, and a newly
  added machine starts on Scan only, which gives its VMs none. The form does not know the mode. Part 2 can.
- For a chat in a saved repository the form offered "GitHub's latest" or "This machine's copy" and sent the choice only
  for a terminal. It is sent for both now (`launch.pullLatest`); the controller already honoured it.

A second reader checked the change against the code and found twelve points. Eleven were right and are settled here; the
steps' untrue cases (the skills, the agent, the worktree, the base branch) were the ones that mattered.

Not checked. A real phone or screen reader, or forced colours on Windows (the rule for them was looked at in Chromium).
All pictures are from Chromium with made-up accounts.

Next. Part 2: the server carries the start, so closing the page no longer loses it.
