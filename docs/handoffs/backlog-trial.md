# The supervised backlog

The last check of [stage 5](stage-5.md) and the first of [stage 6's figures](stage-6.md#what-the-figures-mean) against work
somebody watched. A person starts it, watches it and sends every decision. It uses a real agent, so it needs their
go-ahead and has the provider's usual charges.

**State: not run.**

## What it has to show

| Target | From | Result |
| --- | --- | --- |
| Each task is started once, with one agent at work at a time | Stage 5 | |
| Nothing is accepted or merged without the person | Stage 5 | |
| One failed task is recovered alone, and the others carry on | Stage 5 | |
| Each figure agrees with what the person saw | Stage 6 | |
| A figure that is missing is said to be missing | Stage 6 | |

## Before it

- A controller built from `main` with FIGURES-GATE-6 in it, and one machine connected to it.
- The disposable repository from [checkpoint C](checkpoint-c.md#you-need).
- Four small real tasks that do not touch the same files. Take one from a GitHub issue with the project's label.
- Under Gaffer settings, **Pipelines at once on a machine** set to 1.
- A clock and somewhere to write four times for each task: started, asked for you, answered, done.

## The run

1. Press **Pause queue** on the Factory page. Start the four tasks, each with criteria and a merge stage that waits for you.
   All four should wait, and no session should start.
2. Press **Resume queue**. One pipeline starts and the other three are **Waiting its turn**. When the first waits for you, the
   next one starts.
3. While the second task's agent works, end its session and keep its outcome. The pipeline should wait for you, marked
   **Agent stopped**, and the third should start. Press **Run this stage again in a new session** on the second: it should
   take its turn and start one session, not two.
4. Send one delivery back once, with a reason.
5. Leave one delivery waiting for about ten minutes before you answer it, and write down when it began and ended.
6. Accept and merge each delivery yourself.

## Comparing the figures

Open **Usage**, choose **Today** and read **Factory**. For each task, compare its row with what you wrote down.

| Figure | It agrees when |
| --- | --- |
| Time to finish | It is your "started" to "done", within a minute. Time waiting in the queue is not in it |
| Waiting for you | It is the sum of your "asked for you" to "answered" times, within a minute each |
| Sent back | Once, by you, for the task in step 4, and never for the others |
| Reported cost | It is what each agent's own session page says, added up. A session that reported none is named as missing |

With four finished there is a list and no summary, because a usual time needs five. A fifth task shows the summary too.

Write what was seen in the tables above, each difference as a finding with a number, and the four rows as the baseline the
[roadmap](../roadmap.md#6-show-the-return-on-automation) asks for. Leave a row "Not run" when it was not run.

## Stopping early

**Pause queue** has nothing new start and leaves the agents at work alone. What finished before that still counts.
