## GAFFER-DECISION-ROOM-1: room for a decision, and what came back (28 December 2026)

Finding 24 of [checkpoint C](../checkpoint-c.md): a decision failed once with a model that had decided before. The trial
kept neither the full sentence nor the token count, so the cause is not confirmed. Two that fit are proven and removed.

- A decision asked for 1,024 output tokens; plans and reports ask for 16,384. A model that thinks first could use up the
  1,024 before it chose. A decision now has the same ceiling. It is a ceiling, not a charge, but the worst case costs more.
- The tools allow a reason of 300 characters and reet counted bytes, so 290 characters with curly quotes were refused.
  Decisions, answers and the recommendation on a stage's question now count characters, the instruction too. That last one
  was dropped silently. In a plan, one long reason for a tier refused the whole plan; it is now cut short.
- One sentence stood for a cut-off, text with no choice, nothing at all, several calls and a wrong tool. Each has its own
  now, and so has running past the 90 seconds, which slow thinking models will meet more often under the higher ceiling.

Unchanged: one request for each stop with no retry, three decisions a stage, 90 seconds. A provider that refuses a
ceiling of 16,384 now refuses decisions as it already did plans.

Still open. A refusal and a content filter read as "ended without a decision", or as "wrote a reply but did not choose"
when some text came first, because the provider adapters drop the stop reason. A part's brief (1,000 characters offered,
1,200 bytes kept), a report's summary (3,000 and 4,000) and the summary of a stage's question (2,000 and 2,000) have the
same mismatch. A server that numbers its only tool call 1 and not 0 is read as giving two answers; none is known to.

An unstable test was put right on the way: `TestWaitingForItsTurnIsWrittenOnlyWhereItIsNews` failed once in this pull
request's checks. It read the goroutines to see that a pipeline waits for its turn, and also took the short lock at the
start of `prepareVM` for that wait. It now asks for a goroutine that is parked. With that first lock made slow, the old
test failed 10 times of 10 and the new one never. The product code was right.

A second one failed in the same run: `TestTheVMReportIgnoresAKeptAnswerADayOld` in `internal/scan` starts two background
checks and waited for one, so the other could write into the folder being removed. `blockedCheck` now waits for each.
With a slow write the old test failed 18 times of 700 and the new one never. Again only the test changed.
