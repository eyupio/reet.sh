## DELIVERY-CHECKS-4: Gaffer sends back or waits on GitHub's checks after the verify stage (29 December 2026)

Follows [DELIVERY-VERIFY-4](DELIVERY-VERIFY-4.md) and [GATE-SENDS-BACK-4D](GATE-SENDS-BACK-4D.md). The owner chose
(29 December 2026) that Gaffer sends back what the merge gate sends back, and waits up to an hour for running checks.

- `store.GafferOutcomeSession.GafferUntil` (new JSON field, no migration) is until when a delivery in review is Gaffer's
  to decide. It is written with the arrival from the verify stage, so the hour is counted from there, survives a restart,
  and closes the restart gap of DELIVERY-VERIFY-4. `gafferDecides` reads it with the mode and the outcome's stop;
  `outcomeView` blanks it when it no longer holds, so every page and MCP reads one word for "whose is it".
- `decideUndecided` runs in the merge reconciler's loop and calls `verifyDecides` again, once a minute a delivery.
- `verifyDecides` sends back on `policyFor`'s facts when every criterion passed (not one of its two verify rounds, but one
  of the 3 send-backs), and waits while a required check runs, whatever else is held, so the agent hears it all at once.
- It waits only while it could still accept or send back. At the hour's end it reads GitHub once more, only to name what
  holds the delivery. After a wait with no named required checks it accepts on a second green look (`checksDoneNote`),
  and never while the review threads could not be read.
- `reviewTaken` ends Gaffer's turn with every decision, evidence and criteria edit, and `StopFollowingOutcome` ends it
  too. Gaffer's writes check `gafferDecides` again, so a stop or You decide made while GitHub was read stands (it did not
  before).
- `putRightWords`, shared with the merge gate, tells the agent to answer and resolve threads and to ask the reviewer again.
- `gaffer-pipeline-waiting-delivery` is logged when the delivery becomes the person's, not on arrival, so the figures do
  not count Gaffer's wait as theirs. The acceptance event carries `sentBack` (every send-back) in place of `rounds`.
- `AutoReportEvent` leaves out a delivery that is Gaffer's, so a report by itself is made when it becomes the person's and
  not paid for while nothing is asked of them.
- The delivery figures say sent back "by Gaffer", no longer "by the verify stage", which may have passed everything.

**Not done:** with GitHub's auto-merge on, a pushed fix can merge before it is reviewed, as with every send-back before
this one. A change request stays on GitHub until its reviewer looks again, and a thread until it is resolved, so either
can use up the send-backs. The merge gate itself still takes one green look. Gaffer does not name a conflict when it
sends back for something else. The person's own
send-back still does not tell the agent what the policy holds. Gaffer switched off during a wait leaves the waiting note
until it is on again; the person can decide all the same. No microVM code changed.
