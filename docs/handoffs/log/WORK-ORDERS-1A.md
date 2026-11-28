## WORK-ORDERS-1A: The work orders handoff says what was checked after it was written (2026-11-28)

No code changed. WORK-ORDERS-1 was written before two things happened, so it is corrected in place:

- `npx skills use` was run against a controller built from the branch. It prints the `factory-contract` skill and
  downloads `SKILL.md` and the six topic files into one supporting-files folder, so the entry no longer lists that as
  not checked.
- A review of the pull request found that a work order naming a pathway the dialog had not loaded opened the plan on
  the standard stages. The dialog now reads the pathway list again and, if the pathway still cannot be found, lists one
  problem and opens nothing. `web/tests/work-order.e2e.mjs` gained a case for it, so the suite has 13 cases, not 12.
- The Factory browser suite (`web/tests/gaffer-factory.e2e.mjs`) expects **Copy for your agent** at the head of an
  outcome's menu.

**Still not checked.** A live run on a controller with accounts, a connected machine and a Gaffer provider.
