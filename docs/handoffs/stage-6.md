# Stage 6: what Factory work takes and costs

The live continuation note for [stage 6 of the roadmap](../roadmap.md#6-show-the-return-on-automation). Same process as
stages 4 and 5: one slice per pull request, a regression test that fails without the change, a handoff entry in `log/`, a
changelog fragment where a person would notice, merge when green and reviewed.

**What it is for:** an owner can see how long a delivery took, how much of that was spent waiting for them, how often it was
sent back and what its agents said it cost, and can follow each figure back to what happened.

## The person's decisions (28 December 2026)

- **Order:** these figures come before stage 5's supervised backlog. That run then closes stage 5 and is the first check of
  the figures against work somebody watched.
- **Where:** a **Factory** section on the Usage page, which follows the period chosen there. A pipeline shows its own figures
  under **Usage and budget**.
- **Money:** the cost the agents reported is shown, and what was not reported is said. There are no spending limits in this
  stage.

## Progress

| Slice | Handoff entry | State |
| --- | --- | --- |
| 6-1 One delivery's time, waits, send-backs and cost, on its pipeline | DELIVERY-FIGURES-6 | Merged in #1421 |
| 6-2 The Factory section on the Usage page | USAGE-FACTORY-6 | Merged in #1431 |
| 6-3 The fixture: every figure is traced to its events, and a missing one is never zero | FIGURES-GATE-6 | Merged in #PRNUM |
| The supervised backlog, run by the person: [steps](backlog-trial.md) | | Waits for the person |

Update this table in the pull request that lands a slice.

## What the figures mean

A **delivery** is one Factory pipeline whose stages are all done. It belongs to the period in which it finished. One that
was stopped or failed is counted on its own line and is in no other figure.

| Figure | Worked out from | When it is not known |
| --- | --- | --- |
| Time to finish | Its first stage starting, to the pipeline being done. Time in the queue before the start is not in it | The log does not hold its start |
| Waiting for you | The time it stood waiting for an answer, a delivery review or a merge approval. Overlapping waits count once. A stop that Gaffer decided, or that reet moved to a backup, is not one. A wait ends when the person stops the outcome; the time until they take it up again counts as time to finish | The log begins part-way through, so earlier waits may be missing: "at least" |
| Done first time | Finished with nothing sent back | |
| Sent back | Every time, and by whom: you, your agent, Gaffer's verify stage or the merge gate | As for waiting |
| Tokens and cost | What its sessions' agents reported, each session once | A session that reported none, or that was removed from the history and is older than its dated reports are kept (90 days). "At least" when the log begins part-way through |

- **Every figure says how many deliveries it rests on**, as in "10 of 12 reported a cost". What is missing is left out of
  the sum and named. It is never shown as 0.
- **The usual time is the middle one** (the median), shown from five deliveries on. Under five, the list is shown and no
  summary figure: one long delivery would be most of an average.
- **A cost is the agent's own figure, not a bill.** Currencies are never added together. The words are those the Usage page
  has today.

## How it is built

**From the activity log, worked out when read.** The log already records a stage starting, waiting, being sent back and
finishing, with its outcome, pipeline and session. It is kept for a year unless `REET_EVENTS_KEEP_DAYS` says otherwise, so
past work can be measured from the first day.

Two other ways were left:

- **The pipeline's own record.** A stage done again replaces the times of the attempt before it, and reet keeps the latest
  30 outcomes, so rework is what would be lost.
- **A new table with a row for each finished delivery.** Quick to read, but it starts empty, and it is a second account of
  what happened that could disagree with the log.

1. **6-1 One delivery.** One function that reads a pipeline's events in order and gives its figures, and those figures under
   **Usage and budget**. Every way a wait can end already left an event. Three things did not, and are recorded
   from this slice on: which stage started (its place in the pipeline), the title of a pipeline that finished, because the
   outcome itself may be gone later, and which decision an agent made on a delivery.
2. **6-2 The section.** The same function over every delivery that finished in the period. The figures come first, then the
   deliveries, newest first, each opening its pipeline while reet still has it. Someone who has finished none sees one line
   that says so.
3. **6-3 Fixture.** The stage's ship gate: one fixture delivery with a send-back, a retry, two waits and one agent that
   reports no cost. Each figure is compared with the events it came from.

Then the person runs the backlog: three or four small real tasks through the queue, and compares the figures with what they
saw. Those figures are the baseline the roadmap asks for.

## Not in this stage

- Spending limits, until there are real figures to set one from.
- Comparing agents, models or pathways, until there are enough similar deliveries. The roadmap asks for that too.
- Prices worked out by reet, and anything sent off the server.

## Boundaries

- Fixtures only, until the person runs the backlog. No model is asked anything to make these figures.
- Reading the figures changes nothing: no gate, limit or start depends on them.
- No microVM changes but one, which the person agreed to on 28 December 2026: a microVM that could not be made is logged, so
  that the pipeline counts as failed. How microVMs work is untouched, and their pipelines are counted the same way.
