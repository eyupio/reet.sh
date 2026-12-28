# Checkpoint C: a supervised trial on a disposable repository

Stage 4's ship gate in [the roadmap](../roadmap.md), the second half of the checkpoint in [stage-4.md](stage-4.md). The first
half, the 4A-4 fixture, passes in CI. This half runs the same deliveries against a real machine, a real agent and a real GitHub
repository, with a person watching every step, before unattended work is switched on.

**State: run on 22 and 27 December 2026**, in eight outcomes, with the person sending every decision. What happened is under
[Results](#results). One row was not run (a change request from a second GitHub account), and two were seen only in part.

The rest of this page is the plan, written on 21 December 2026 after every planned stage 4 slice had landed. It needs the
person's authorisation, because it uses a real agent (and so the provider's usual charges), a real machine and a real repository.
Nothing here runs by itself: the person starts each outcome and sends each decision.

## Targets

| Target | Result |
| --- | --- |
| One delivery and one merge per pipeline, through a reload, a resent approval and a merge session that ends early | Met |
| No merge on outdated evidence: a changed head, a failing check, an open thread or a change request after acceptance holds the merge and says why | Met after a fix: Trial 3 merged a commit nobody had reviewed ([Results](#part-2)). The change request was not run |
| Feedback reaches the worker: a failed gate sends the work back, at most three times without the person | Met |
| Every stuck item in Home has a next action that matches what happened | Met, as seen on the Factory page. Home was not looked at separately |
| Nothing weakened silently: no merge without the person's approval, no override without a reason, the project's policy applied as set | Met, except that nobody confirmed the override button is disabled before a reason is typed |

## Results

Each trial was one outcome with one pipeline, and trials 1 to 7 each left one pull request in the trial repository. Dev was
redeployed between trials as fixes landed, so no single build ran them all: trials 5 to 8 ran on b94dd66 or later, and trials 7
and 8 on 620e400 (#1387). Every stage ran on Claude Code.

### Part 1

| Row | Result | Seen |
| --- | --- | --- |
| Accept the delivery | Passed | Trials 1, 2 and 5 to 7: "Ready to merge", nothing merged before the approval, then one merge |
| Approve from two windows | Passed | Trial 6: one approval recorded, one merge session, one merge. The second window was told "That outcome changed. Reload it before trying again." |
| End the merge session after the merge | Passed | Trial 7: the pull request merged at 11:38:49, the session was ended at about 11:40, and the stage run again was done one second after the approval, with no new session: "Already merged on GitHub, so no merge session was started" and the pull request's address. Following had been stopped on that stage before the merge, which is why it was not handed over first |

### Part 2

| Row | Result | Seen |
| --- | --- | --- |
| A commit after the acceptance | **Failed in Trial 3**, passed in Trial 4 after a fix | Trial 3: a commit pushed five seconds after the merge was approved was merged with nobody having reviewed it, and the pipeline finished as if nothing was wrong. Fixed in #1324 (MERGE-PIN-1). Trial 4: a commit pushed before the approval was refused. A push after the approval was not tried again on the real machine; its tests cover it, and Trial 7's merge agent was given the accepted commit |
| A failing check | Passed | Trial 4: sent back to the work stage for `locked`, and the next delivery held back for it |
| An open thread | Passed in effect | Trial 4: refused, naming the thread. The pipeline had used its three send-backs, so it waited for the person instead of going back |
| A change request | **Not run** | It needs a second GitHub account. The person chose to skip it |
| A check still running | Passed | Trial 4: waited for `slow`, then merged by itself, once |

### Part 3

All in Trial 4.

| Row | Result | Seen |
| --- | --- | --- |
| Acceptance held back for `locked` | Passed | It could not be accepted |
| Override with a reason | Passed in part | Accepted over the policy with the reason recorded. Whether the button stays disabled until a reason is typed was **not confirmed** |
| What the policy holds changes during the review | Passed | Refused until looked at again, then the open thread was named too |
| The override is taken away | Passed | Nothing merged, and the work went back for `locked` |

### Part 4

| Row | Result | Seen |
| --- | --- | --- |
| Three send-backs by the person | Passed | Trial 6: each reason reached the worker and was done |
| A fourth over MCP | Passed | Trial 6: refused with the plan's sentence and what was tried. Nothing changed |
| A fourth by the person | Passed | Trial 6. It was sent to the merge stage, where the dialog then started, so no work was done again (finding 20) |
| A failing check past the limit | Passed | Trial 6: nothing merged and no agent started. The note names `locked` and says it has been sent back 4 times |
| Same agent and model for the verify | Passed | Trial 7: "it ran on the same agent and model as the work, so it is not an independent review". Nothing was accepted by itself |

### Part 5

All in Trial 8, on the Factory page.

| Row | Result | Seen |
| --- | --- | --- |
| The agent stops as a stage launches | Passed | "Not sure it started" with **Check the machine** and no Try again. Once the machine was back, the check said that launch had started no session. A launch that had started one was not tried |
| A failed stage on a machine that is offline | Passed | "Waiting for" the machine with no Try again. **Failed** and **Try again** came back with the machine |
| Stop following while a worker runs | Passed | "Not followed", the worker said to be still running, **Follow again** and **Stop the worker…** apart |

### Findings

What the person or the session noticed on the way, in the order it was found.

| | Finding | State |
| --- | --- | --- |
| 1 | A long command could not be approved from the Factory page | Fixed in #1318 |
| 2 | A request that timed out left reet saying it was still waiting | Fixed in #1319 |
| 3 | A stopped goal did not stay stopped with its reason | Fixed in #1321 |
| 4 | Accepting a delivery took scrolling and a second button | Fixed in #1322 |
| 5 | Nothing said that a waiting request closes after five minutes | Fixed in #1387 |
| 6 | "Open the chat to read it all" is not a link | Fixed in #1400 |
| 7 | The three run choices were hard to see before starting | Fixed in #1323 and #1326 |
| 8 | When a machine update cuts a session off for some seconds, Gaffer replaces it before it reconnects | Fixed in #1396 |
| 9 | Gaffer's review blames a failed call for a request nobody answered | Fixed in #1401 |
| 10 | Part 1's third row named a button that a followed pipeline does not have | Fixed here |
| 11 | A commit pushed after the merge was approved was merged unreviewed | Fixed in #1324 |
| 12 | "Push it, or review what is there" is said when GitHub is the one ahead | Fixed in #1400 |
| 13 | An ended stage session says "You ended this Claude Code chat", whoever ended it | Fixed in #1400 |
| 14 | A file edit's card shows only its name, and "Allow this command for this session" is only in the session | Fixed in #1401 |
| 15 | A request took a while to show in the Factory | Fixed in #1327 |
| 16 | "Merge approved for …" stays on the page after a refusal, and after the pipeline has finished | Fixed in #1400 |
| 17 | A delivery that came back for review does not say why in its waiting box | Fixed in #1400 |
| 18 | An open delivery review does not notice a changed project policy until it is reloaded | Fixed in #1401 |
| 19 | A started run's three choices could not be changed on their own | Fixed in #1386 |
| 20 | **Send back…** from Ready to merge started on the merge stage | Fixed in #1387 |
| 21 | The note past the send-back limit is one long paragraph | Fixed in #1400 |
| 22 | A tab that had been in the background showed the last step's buttons | Fixed in #1387 |
| 23 | A note named a button that does not exist ("resume the goal") | Fixed in #1387 |
| 24 | Gaffer's decision failed once with "model did not return a decision", with a model that had decided before | Likely causes removed in #1436; not confirmed, and the next failure says what came back |
| 25 | The countdown shows too long for an approval first raised while the machine is disconnected | Fixed in #1434 |
| 26 | A request closed early by **Stop** is said to have waited "until it expired" | Fixed in #1400 |
| 27 | A merge stage run again asks to approve a merge GitHub already has | Fixed in #1401 |
| 28 | A merge stage reet closes itself says "your agent moved it on" | Fixed in #1400 |
| 29 | "Archive all … finished outcomes" counts an outcome that is not followed while its worker still runs | Fixed in #1401 |
| 30 | A pipeline that is not followed does not say that its agent waits for an approval | Fixed in #1401 |
| 31 | The "Not sure it started" note runs two sentences together and says both to retry and to check | Fixed in #1400 |
| 32 | The "Waiting for" note ends "Try again to start it" when Try again is not offered | Fixed in #1400 |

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
| On a new outcome, approve the merge and end its session (**End session…** in the session, with **Stop following the outcome** unticked) as soon as GitHub shows the pull request merged, then **Run this stage again in a new session** and approve the merge once more | No second merge session: the stage is recorded done with the pull request's address | The stage's history and the pull request |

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
| **Stop following**, in the pipeline's **⋯** menu, while a worker runs | "Not followed", saying the worker is still running, with **Follow again** and **Stop the worker…** as separate actions | Home and the machine's sessions |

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
- The 40-check cap on what the machine inspects. It was fixed later for a current machine (CHECK-CAP-4C in stage-4.md).

## After the trial

The results are above, in stage-4.md's progress table and in the roadmap. Each open finding becomes its own slice with a
regression test, as in stages 3 and 4, or is grouped with others on the same surface. Stage 5's local queue was started
before the trial at the person's word (21 December 2026, [stage-5.md](stage-5.md)); its GitHub intake starts only when the
targets are met and the person says so.
