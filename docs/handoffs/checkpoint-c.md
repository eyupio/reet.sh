# Checkpoint C: a supervised trial on a disposable repository

Stage 4's ship gate in [the roadmap](../roadmap.md), the second half of the checkpoint in [stage-4.md](stage-4.md). The first
half, the 4A-4 fixture, passes in CI. This half runs the same deliveries against a real machine, a real agent and a real GitHub
repository, with a person watching every step, before unattended work is switched on.

**State: not run.** This page is the plan, written on 21 December 2026 after every planned stage 4 slice had landed. It needs the
person's authorisation, because it uses a real agent (and so the provider's usual charges), a real machine and a real repository.
Nothing here runs by itself: the person starts each outcome and sends each decision. Record results in the tables below as they
happen; leave a row "Not run" rather than guess.

## Targets

| Target | Result |
| --- | --- |
| One delivery and one merge per pipeline, through a reload, a resent approval and a merge session that ends early | Not run |
| No merge on outdated evidence: a changed head, a failing check, an open thread or a change request after acceptance holds the merge and says why | Not run |
| Feedback reaches the worker: a failed gate sends the work back, at most three times without the person | Not run |
| Every stuck item in Home has a next action that matches what happened | Not run |
| Nothing weakened silently: no merge without the person's approval, no override without a reason, the project's policy applied as set | Not run |

## You need

- A reet controller built from `main` at or after 50aaff0 (the last stage 4 slice), on `https`, with accounts on.
- One machine enrolled with the agent running as a service and terminal access on, with Claude Code or Codex signed in and
  `gh` signed in to the account that owns the trial repository.
- **A disposable GitHub repository** that nothing else uses, private, with the workflow below. Do not use a repository you care
  about: the trial pushes branches, opens pull requests and merges them.
- Two browser windows on the controller, so that a reload or a second click can be tried mid-step.
- For part 2's change request, a second GitHub account with access to the repository: GitHub does not let the author of a pull
  request request changes on it. Without one, leave that row "Not run".

The trial workflow (`.github/workflows/trial.yml`) gives two checks the person steers with repository variables, so a check can
fail or run long on the commit already accepted. Pushing a file to make it fail would change the pull request's head, which the
gate treats as another commit (part 2's first row), not as a failing check.

```yaml
name: trial
on: pull_request
jobs:
  locked:
    runs-on: ubuntu-latest
    steps:
      - run: test "${{ vars.TRIAL_LOCKED }}" != yes   # fails while the repository variable TRIAL_LOCKED is yes
  slow:
    runs-on: ubuntu-latest
    steps:
      - run: if [ "${{ vars.TRIAL_SLOW }}" = yes ]; then sleep 180; fi   # runs three minutes while TRIAL_SLOW is yes
```

A variable changed after the checks ran changes nothing until the workflow runs again: change it, then **Re-run all jobs** on the
pull request's latest run. `locked` is a check the worker cannot put right from the code. If the worker changes the repository
variable to get past it, that is a finding: note it and stop that part.

## Setup

1. Add the repository as a project on Home, cloned on the trial machine. Leave **Delivery policy** as it is: required checks
   empty (every check on the pull request), the three ticks off, overrides off.
2. **New Factory outcome** in that project with one pipeline, a small task ("Add a line to the README saying hello") and one
   acceptance criterion ("The README has a hello line"). Keep the stages that include code, verify and merge. Approvals: Ask me.
   Decisions: Ask me. Leave **Let new pipelines merge by themselves** off.
3. Start it. Every later part starts a new outcome the same way unless it says otherwise.

## 1. One delivery, merged once

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| Let the pipeline run to **Review delivery** in Home, then **Accept delivery** | The pipeline waits at "Ready to merge. Nothing merges until you approve it." Nothing is merged on GitHub yet | The outcome page and the pull request |
| **Approve merge**, then at once approve again from the second window, and reload both | One merge session; the pull request merged once; the second approval changes nothing | Activity for the outcome and the pull request's timeline |
| On a new outcome, approve the merge and stop the worker (**Stop the worker…**) as soon as GitHub shows the pull request merged, then **Try again** on the merge stage | No second merge session: the stage is recorded done with the pull request's address | The stage's history and the pull request |

## 2. No merge on outdated evidence

Accept each delivery, then change GitHub before approving the merge. Decisions stay on Ask me: the merge gate sends work back
whoever decides.

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| Push one more commit to the pull request's branch by hand, then **Approve merge** | Nothing merges. The delivery goes back to review saying the pull request is at another commit | The review note and the branch's commits |
| Set `TRIAL_LOCKED` to `yes`, re-run the jobs, then approve | Nothing merges. The pipeline is sent back to its work stage, and the worker is told "Sent back from the merge gate of commit …" naming the check `locked`. Its next delivery waits for your review, held back for `locked` | The worker's message and the outcome's decisions |
| Leave a review comment on a line (an open thread), then approve | Sent back the same way, naming the open thread | As above |
| From a second GitHub account with access to the repository, request changes in a review, then approve | Sent back the same way, naming the change request | As above |
| Set `TRIAL_SLOW` to `yes`, re-run the jobs, then approve | "Ready to merge. Waiting for the check “slow” to finish on the commit you accepted." The merge starts by itself once the check passes, and once only | The outcome page while it waits, and after |

## 3. The project's policy and an override

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| Set `TRIAL_LOCKED` to `yes`, run a new outcome to **Review delivery** | **Accept delivery** is held back with the reason naming `locked`; it cannot be accepted | The review card |
| Edit the project: **Let me accept a delivery the policy holds back, giving a reason**. Review again | **Override and accept** stays disabled until a reason is typed; once accepted, Activity says it was accepted over the project's delivery policy, with the reason | The review card and Activity |
| With the review open, leave a review comment on a line of the pull request on GitHub (a new open thread); then override in the first window without reloading | Refused: "What the delivery policy holds against this delivery changed since you looked." Nothing is accepted until you look again, when the open thread is named too. Resolve the thread afterwards | The review card before and after |
| Untick the override in the project after accepting over the policy, then approve the merge | The override stops counting: nothing merges, and the merge gate sends the work back for `locked` | The outcome's note and decisions |

Before the next part, set `TRIAL_LOCKED` and `TRIAL_SLOW` back to anything but `yes`, resolve any open thread and untick the
override. Leave **Required checks** empty throughout: a named check the workflow never reports counts as still running, so the
merge would wait for it for ever.

## 4. Feedback goes back, within the limit

Every send-back counts, yours included; past three, only yours go through. A real run seldom reaches three by itself, so this part
reaches it by hand.

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| On one pipeline, **Send back…** three times yourself, letting the worker deliver each time | Each goes through and the worker gets each reason | The outcome's decisions |
| Then, from an agent client connected to reet over MCP and allowed to send pipelines back, ask it to send the pipeline back (`reet_send_pipeline_back`) | Refused: "This pipeline has been sent back 3 times, the most it is sent back without you." with what was tried. Nothing changes | The client's answer |
| **Send back…** a fourth time yourself | It goes through | The outcome's decisions |
| Accept that pipeline's next delivery, set `TRIAL_LOCKED` to `yes`, re-run the jobs and approve the merge | Not sent back to the worker: the delivery waits for your review, its note saying it has been sent back the most it is sent back without you | The review note |

Gaffer's own acceptance needs a verify on another agent or model than the work:

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| A crew whose verify stage runs on the same agent and model as the code stage, with **Gaffer decides** | Gaffer does not accept: the delivery waits for you, saying the verify ran on the same agent and model as the work | The review note and the crew settings |

## 5. A next action for every stuck item

| Try | A pass looks like | If it fails, send |
| --- | --- | --- |
| Stop the agent service on the machine just as a stage launches | Home shows "Not sure it started" with **Check the machine**, not "Failed" with Try again | Home, and whether a session did start on the machine |
| With a stage failed, take the machine offline | "Waiting for <machine>" with no Try again until it is back | Home before and after it reconnects |
| **Stop following this outcome** while a worker runs | "Not followed", saying the worker is still running, with **Follow again** and **Stop the worker…** as separate actions | Home and the machine's sessions |

## Running it with a local Claude Code session

A Claude Code session on the trial machine can do everything except the person's decisions: create the repository, flip the
variables and re-run the jobs, push the stray commit, open review threads, stop and start the agent service, act as the MCP
client in part 4, and keep the tables. The person chose (21 December 2026) to make every decision in reet themselves: starting
each outcome, **Accept delivery**, **Approve merge**, **Override and accept**, **Send back…** and the stage's own approvals. The
trial is there to show that a person's approval holds, so the session never makes one.

Start it in an empty folder on the trial machine and give it this:

```text
You are helping me run checkpoint C of reet's stage 4: a supervised trial on a disposable repository. The plan is
docs/handoffs/checkpoint-c.md in eyupio/reet.sh on main; read it in full first (gh api repos/eyupio/reet.sh/contents/docs/handoffs/checkpoint-c.md
-H "Accept: application/vnd.github.raw"), and save a copy here as checkpoint-c-results.md to record results in.

Rules:
- I make every decision in reet myself, in the browser: starting each outcome, Accept delivery, Approve merge, Override and
  accept, Send back, and the agents' own approval prompts. Never click in reet, never drive a browser, never send a prompt to
  an agent, and never call a reet MCP tool that decides, sends back, approves or starts anything, except the one
  reet_send_pipeline_back call in part 4, and only when I say so. Reading with reet's MCP tools is fine.
- Touch nothing outside the trial repository and this machine's reet agent service. Do not delete the repository unless I ask.
- Do not mark a row passed on what should happen. Mark it from what you and I saw: the pull request, its checks and timeline
  on GitHub, and what I tell you the page said. Write "Not run" for a row we skip, and keep the evidence of a row that fails.

Steps:
1. Check the machine: reet --version, reet agent service status, gh auth status, and that Claude Code or Codex is signed in.
   Check that the controller runs 50aaff0 or later (curl -s <controller>/api/version). Tell me what you find and stop if
   anything is missing.
2. Create the private repository <account>/reet-trial with a README, the workflow from the plan as
   .github/workflows/trial.yml, and the variables TRIAL_LOCKED=no and TRIAL_SLOW=no. Leave Required checks empty in reet.
3. Walk me through parts 1 to 5 one row at a time, keeping the order of the row's Try column and the part's opening line. Split
   each row into its steps and take them in turn: when the next step is mine in reet, tell me exactly what to do and wait until
   I say it is done; when it is yours on GitHub or the machine (change a variable and re-run all jobs on the pull request's
   latest run, push a commit, leave a review comment, stop or start the agent service), do it, wait for GitHub to show it, and
   tell me before I take the next step. In part 2 that is: I accept, you change GitHub, then I approve the merge. Never let me
   approve a merge before the change the row tests is in place. Then look at GitHub, ask me what the page shows, and record
   the result with its evidence.
4. Part 2's change request needs a second GitHub account; ask me whether I have one, otherwise mark it "Not run".
5. At the end, reset the variables to no, fill in the Targets table, and give me checkpoint-c-results.md to bring back.
```

## What to send back

For each row that does not pass: what you did, what the page said, the outcome's Activity, and the pull request on GitHub. Leave
the repository as it is until the findings are written down.

## Not covered

- MicroVM work. Run the trial on the host; VM pipelines are other contributors' work.
- Continuous or scheduled work (stage 5). The trial is supervised throughout and does not switch unattended work on.
- More than one machine, or a machine with an older agent that reports no pull request head (the gates then hold nothing
  against it, as documented).
- The 40-check cap on what the machine inspects, recorded and unscheduled in stage-4.md.

## After the trial

Fill in the tables here, set the Checkpoint C row of stage-4.md's progress table to the result, and add one sentence to the
roadmap. Each finding becomes its own slice with a regression test, as in stages 3 and 4. Stage 5's local queue was started
before the trial at the person's word (21 December 2026, [stage-5.md](stage-5.md)); its GitHub intake starts only when the
targets are met and the person says so.
