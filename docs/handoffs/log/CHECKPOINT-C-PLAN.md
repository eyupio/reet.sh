## CHECKPOINT-C-PLAN: The plan for checkpoint C's supervised trial (21 December 2026)

Stage 4's ship gate, in [the roadmap](../../roadmap.md) and [stage-4.md](../stage-4.md). Every planned stage 4 slice had landed;
the supervised trial on a disposable repository was the one item left, and it needs the person's authorisation. The person chose
to have the plan written first.

- [checkpoint-c.md](../checkpoint-c.md) is the plan: what to set up (a disposable repository with a two-check workflow steered
  by repository variables, one machine, one agent), five parts with what to try, what a pass looks like and what to send back,
  and a targets table left at "Not run".
- The checks are steered by repository variables and a re-run, not by files pushed to the branch, because a push changes the
  pull request's head and the gate then treats it as another commit rather than a failing or running check.
- The send-back limit is reached by the person's own send-backs and checked with an MCP send-back, since a real run seldom
  reaches three automatic send-backs: Gaffer does not accept a delivery while a required check fails.
- Each expected result was checked against the code and the handoff entries of the slice it covers (MERGED-ONCE-4A,
  MERGE-GATE-NAMES-4C, OVERRIDE-4C, SEND-BACK-LIMIT-4D, GATE-SENDS-BACK-4D, INDEPENDENT-VERIFY-4C and the 4B entries), and
  the labels against `web/src`.

Tests: none; documentation only.

**Not done:** the trial itself. Nothing was run against a real machine, agent or repository, and no result is recorded. No
microVM code changed.
