## GAFFER-DECISION-ROOM-1: room for a decision, and what came back (28 December 2026)

Finding 24 of [checkpoint C](../checkpoint-c.md): a decision failed once with a model that had decided before. The trial
kept neither the full sentence nor the token count, so the cause is not confirmed. Two that fit are proven and removed.

- A decision asked for 1,024 output tokens; plans and reports ask for 16,384. A model that thinks first could use up the
  1,024 before it chose. A decision now has the same ceiling. It is a ceiling, not a charge, but the worst case costs more.
- The tools allow a reason of 300 characters and reet counted bytes, so 290 characters with curly quotes were refused.
  Decisions, answers and the recommendation on a stage's question now count characters. That last one was dropped silently.
- One sentence stood for a cut-off, text with no choice, nothing at all, several calls and a wrong tool. Each has its own
  now, and so has running past the 90 seconds, which slow thinking models will meet more often under the higher ceiling.

Unchanged: one request for each stop with no retry, three decisions a stage, 90 seconds. A provider that refuses a
ceiling of 16,384 now refuses decisions as it already did plans. A refusal and a content filter still read as "ended
without a decision", because the provider adapters drop the stop reason.
