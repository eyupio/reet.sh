## SMALL-FIXES-28-DEC: a late "moved on", a long question and a refusal (28 December 2026)

**A wait shown too short.** `TestEveryFigureOfADeliveryIsTracedToItsEvents` failed on main at `58d2d33` (222 ms of waiting for
347), which held back that commit's binary release. The product was wrong, not the test. "Moved on" is logged by the
request once the move is made, and on a slow runner the controller had by then logged "waiting for delivery"; the late
line ended that wait. A pipeline that waits for a delivery or merge decision cannot be moved on, handed over or tried
again, so a line that says so then belongs to the wait before it, which is counted on its own (`decide` and `moved` in
`internal/gaffer/delivery_figures.go`). The same goes for a delivery accepted and then waiting for its merge. Old logs
are read right too, as the figures are worked out on each read.

**A question from Gaffer over 2,000 bytes** failed the review and was lost. It is now clipped, as a handover already was.

**A refusal.** The provider adapters kept only "cut at the length limit". `elicore.Event.Refused` now carries Anthropic's
`refusal`, and `content_filter` and the `refusal` field of the OpenAI protocol, and the four readers say so: plan, report, decision, and the turn
behind chats and stage reviews.

- A chat keeps the words that came and what its tools did, with a sentence that the provider declined to finish.
- A review that chose nothing because of it says so, and Gaffer follows again once the agent moves on, as before.
- An instruction already sent stands, also when the review had no words.
- A tool call that came with the refusal is not used, as with a cut answer: it may be only its start.
- A first answer with no words at all fails, as before, now with this reason.

**A note** asked to "Resume" with a capital, which the Factory page's replacement by its own button's name missed. Reworded.

Left as they are:

- "Tried again", and moving a stopped stage to another agent, are also logged after the act. If the next start fails
  first, the rest of that second wait is not counted, so a delivery retried against a machine that is away can show one
  wait too few.
- The other byte limits (a part's brief, a report's summary) still refuse.
- Other stop reasons are not named, and a refusal sent as text with an ordinary ending cannot be told from an answer.
