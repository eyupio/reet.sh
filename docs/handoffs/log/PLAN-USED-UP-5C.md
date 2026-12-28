## PLAN-USED-UP-5C: queued work waits for a used-up plan (28 December 2026)

Roadmap stage 5, item 3, brought forward by the person. With one pipeline at a time, a worker that hit its usage limit gave
its place up and the next pipeline started on the same used-up plan, so one plan stopped the whole queue.

- `planUsedUp` (`internal/gaffer/outcome_plan_wait.go`) is asked before a stage takes its place. It holds only when the
  stage's choice and every backup still to try have figures under six hours old at 0% left. A backup without figures is
  still tried after a limit stop, so it is not held. A window that covers other models only does not count.
- OpenCode's figures are its Go plan's, so only `opencode-go/` models are held on them. A pipeline in a microVM is judged on
  that machine's own figures once it is made, never on its host's.
- Such a pipeline has `place: "plan"`. It holds no place, is not counted ahead of others while its plan is used up, and does
  not count as one of the three outcomes that may be starting. Once the plan is back the usual order holds.
  `planResets` is a time, not words: the page writes it in the person's own time zone.
- **Start it anyway** keeps the request of that one start in `planAnyway`. The next stage, or the same one done again, is
  judged afresh.
- `limitStop` remembers, in memory, when an agent on a machine last hit its limit. A reading older than that is read again
  at once, once for that stop, also when a stage is balanced; a second stage that looks meanwhile waits for the answer too.
  Every stage start may now ask for figures older than 30 minutes, at most once in ten minutes a machine and for five
  seconds. Before, only a stage with a backup did.

An independent review of the first version reproduced its faults one by one; each is put right here with a test.

MicroVM code: one word in `internal/store` lets the step list of a pipeline held this way stand as it does in line.

Not covered:

- Balancing (as before) judges an OpenCode model on any key by the Go plan, and a pipeline in a microVM by its host.
- A microVM that sleeps while it waits gives no figures after six hours, so its stage then starts.
- A stage that has already stopped stays the person's. One on a used-up backup, with another to try, starts, stops and asks
  the person, as before.
- A plan shared by two machines is judged on each machine's own reading.
- No real agent or plan was used. Whether every agent's own limit message is recognised is not known (`UsageLimited` knows
  seven phrases).
