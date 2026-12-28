## PLAN-USED-UP-5C: queued work waits for a used-up plan (28 December 2026)

Roadmap stage 5, item 3, brought forward by the person. With one pipeline at a time, a worker that hit its usage limit gave
its place up and the next pipeline started on the same used-up plan, so one plan stopped the whole queue.

- `planUsedUp` (`internal/gaffer/outcome_plan_wait.go`) is asked before a stage takes its place, also before its microVM is
  made. It holds only when the first choice and every backup have figures under six hours old at 0% left. A backup without
  figures is still tried after a limit stop, so it is not held. A window that covers other models only does not count.
- Such a pipeline has `place: "plan"`. It is out of line, so it is not counted ahead of others and holds no place.
  `planResets` is a time, not words: the page writes it in the person's own time zone.
- **Start it anyway** sets `planAnyway` to that stage's number. The next stage is judged afresh.
- A usage-limit stop newer than the machine's reading has the figures read again at once, once for that stop. Every stage
  start may now ask for figures older than 30 minutes, at most once in ten minutes a machine and for five seconds. Before,
  only a stage with a backup did.

MicroVM code: one word in `internal/store` lets the step list of a pipeline held this way stand as it does in line.

Not covered: a stage that has already stopped stays the person's. A plan shared by two machines is judged on each
machine's own reading. No real agent or plan was used. Whether every agent's own limit message is recognised is not known
(`UsageLimited` knows seven phrases).
