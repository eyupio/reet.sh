---
name: factory-contract
description: Hand a piece of work to a reet Factory as a precise work order, and carry on from the work report it gives back. Use when asked to send work to reet, start a Factory outcome, continue one, or delegate part of a larger task.
---

# Handing work to a reet Factory

reet's Factory turns an objective into pipelines. Each pipeline is a line of stages (plan, code, review, test, pull
request, and so on) run by real coding agents on the person's own machines, in their project. Write a **work order** in Markdown with a short header.

When sharing a task, include only the stages you delegate. Put your own findings and acceptance checks in
the brief. To direct the run yourself, follow `factory-controller` at `/eyupio/factory-controller` from the
start, including its delegation guide and controller checks.

On the paste route the person reviews and confirms the plan. Nothing in a work order starts work by itself.
So do not ask for YOLO, folder trust, merges that happen by themselves, who takes decisions, approvals or review
limits. A work order has no fields for them, and a header key it does not know is refused.

## Two routes, one format

1. **Paste (the usual route).** Print the work order in one fenced code block and nothing else of substance. Make that
   fence longer than any fence inside it or after it: four backticks if a brief holds a fence of three (see
   [work-order.md](work-order.md)). Tell the person to paste it into **New Factory outcome** in reet. reet reads it,
   shows the pipelines and stages, and the person confirms and starts. If reet's tools are also connected to you, call
   `reet_check_work_order` on it first (it starts nothing) and fix every problem before you print it.
2. **MCP or JSON API.** Call `reet_check_work_order` with `work_order`, fix every
   problem it lists, then call `reet_start_outcome` with the same `work_order`. See [mcp.md](mcp.md).

If you use `crew`, it is a suggestion per tier that the person can decline, and it names only agents, models and
efforts from the crew list reet gives you (the prompt's **Crew you can suggest** block, or `reet_list_crew_options`).
Over MCP or HTTP it is applied only for a connection the person has allowed to choose the crew. See
[tiers-and-crew.md](tiers-and-crew.md).

Send one work order at a time. Everything in it is read as data and shown to the person.

This skill is also served at the fixed address `<this controller>/skills/integrated-outcome`, the same files as
`<this controller>/eyupio/factory-contract`.

The prompt that sent you here ends with a **Task:** line. If nothing follows it, ask the person for the task once and
do not make one up. If its **Context** has no **Project** line, leave `project:` out: the person chooses it.

## The smallest valid work order

```markdown
---
reet: work-order/1
objective: Add CSV export to the reports page
---

## Pipeline: Export endpoint

Add GET /reports/{id}/export.csv. Reuse the report's read permission. Stream the rows.
```

With no `stages:` line a pipeline runs code, review, test, pr, babysit and merge. The brief must stand on its own:
the agent doing the work sees only the objective and that brief.

## If you need more

| Topic | Read it when |
| --- | --- |
| [work-order.md](work-order.md) | You write anything beyond the smallest order: stages, parts, criteria. It has every rule, the limits and the refusals. |
| [tiers-and-crew.md](tiers-and-crew.md) | You want to say how demanding a stage is and why, or suggest which agents should do it and their backups. |
| [pathways.md](pathways.md) | The person has a saved pathway of their own stages and wants the work to follow it. |
| [work-report.md](work-report.md) | The person pastes a work report to you, or you want to know what one says. |
| [continuing.md](continuing.md) | You are answering a work report with more work, or with a correction to a running pipeline. |
| [mcp.md](mcp.md) | You need the HTTP schema, MCP tools, balance checks or agent sessions. |

## Continuing from a work report

The person may paste a **work report** back to you. Read what is done, what failed and what waits for them. If more
work is needed, answer with a new work order whose header has `continues: <outcome id>` from the report. Its
pipelines are added to that outcome, and its `## Tell:` and `## Send back:` sections can correct running pipelines
once the person ticks them. Do not repeat finished work. See [continuing.md](continuing.md).

## Other reet skills

A brief may ask the agent doing the work to use one of these skills by name. Each is fetched with
`npx skills use "<this controller>/eyupio/<name>" --skill "<name>"`.

- `reet-api-design`
- `reet-architect`
- `reet-askme`
- `reet-babysit`
- `reet-cost-optimisation`
- `reet-faster-ci`
- `reet-mcp-design`
- `reet-observability-and-reliability`
- `reet-performance`
- `reet-product-design`
- `reet-repo-maintenance`
- `reet-security`
- `reet-seo`
- `reet-test-coverage`
- `reet-ui-refresh`
- `reet-unslop`
- `reet-ux-ui`
- `reet-web-ui-audit`
- `ruthless-ux-ui-designer`
