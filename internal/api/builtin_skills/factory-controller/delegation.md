# Share a task with reet

A person can ask their external agent or harness directly.

> Fix CSV escaping in the reports project. Control Factory over MCP. Use your own model to
> check the requirements and review the result. Save your tokens by delegating implementation
> and regression tests to capable reet agents within my saved preferences. Show me the evidence.
> Stop before opening a pull request.

## Decide who does what

1. Split the task into verifiable results. Keep decisions, private context and work needing your
   own tools with you. Use your own models, efforts and authorised helpers where available.
   For a small task, check that briefing and reviewing a handover will actually save work.
2. Prefer reet for context-heavy work near the checkout, such as tracing callers, editing code,
   running a suite and reducing failures to a short diagnosis. Check [api.md](api.md) first.
   Match the project's machine, tools, access and model capabilities to each result. A listed
   model alone does not establish that it can run the project's tests.
3. Start with saved tiers and backups. Choose the least costly suitable effort the model supports.
   Check model-specific balances, the person's low threshold and backup order. Skip exhausted
   choices. Prefer healthy authorised alternatives to low or uncertain ones. If none fit, keep
   the piece locally when authorised and feasible, or explain the gap. Delegation uses reet
   quotas and may still cost money.
4. Give each change one owner. Put only delegated stages in the order. Factory schedules agents
   on reet machines. Your own work runs in your harness, outside those stages. Pass the relevant
   findings in the brief, without secrets, transcripts or references to files only you can see.
   If you keep all the work, there is no outcome to start.

## Example split

You establish the CSV rules. Two reet agents implement and test. You review the evidence.
These example model names stand in for IDs from the project's crew list. Replace them before use.
Omit the crew line to use saved choices. Explicit stages keep publishing and merging out of scope.

```markdown
---
reet: work-order/1
objective: Preserve quoted fields in CSV exports
crew: heavy=claude/model-02/high, standard=opencode/listed
---

## Pipeline: CSV escaping
stages: code, test
tiers: code=heavy, test=standard

Fix the reports exporter. Quote fields containing commas or quotes and double embedded quotes.
Keep the current column order. Return changed paths, revision, test command and result.

### Criteria
- A CSV reader recovers the original comma and quote characters.
- The existing export tests still pass.
```

Dry run with the same project and starting agent you will use. Check the resolved stages even
when you specified a crew. A connection without crew selection can get the saved crew instead.
The criteria add a verify stage on the heavy tier here. Budget for that stage as well.
If the plan is unsuitable, revise it or stop.

Check each stage's planned skills before adding guidance. Use `reet_recommend_skills` with
`task` and `stage` to find relevant instructions. Check tool access separately.
Only if the person requested that change, use `reet_choose_stage_skill` with `action: "use"`,
`skill_id`, `revision`, `outcome_id`, `pipeline`, `stage`, the current pipeline's `updated_at` as
`seen_updated_at`, `part` if split and `confirm: true`. It takes effect at the next stage start.

At each controller event follow [loop.md](loop.md). Compare the reply with the criteria. If
you can access the same revision, use your own specialist or tools for an independent check.
Otherwise ask for a focused diff or missing evidence via `reet_tell_pipeline_agent`. Never
claim to have run a check you only read about. Include relevant findings in the handover
when moving on. Avoid repeating the stage or pulling full logs into your context. Report who
did each part, what passed and what remains uncertain.
