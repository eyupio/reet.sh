# Continuing an outcome

After a work report, you may add work to the same outcome, and correct the pipelines that are running. Answer with a work order whose header carries the outcome's
id from the report:

```markdown
---
reet: work-order/1
continues: 0123456789abcdef0123456789abcdef
---

## Pipeline: Refuse other teams

The export endpoint lets a reader of another team's report download it. Refuse that with a 403 and add a test.

### Criteria

- A reader of another team's report is refused
```

Rules:

- `continues` is the outcome id exactly as the work report gives it. A value that is not an id is refused:
  `continues takes an outcome's id, as written in its work report.`
- `objective` is not needed and is ignored: the outcome keeps its own.
- `crew:` is refused. The outcome's crew was chosen when it started. Give the new stages a tier with `tiers:` instead.
- `project:` is not needed. The outcome stays in its project. Over MCP, if given, it must name that project. On paste
  it is not checked: the pipelines join the outcome's project whatever it says.
- reet checks that the outcome is one of the person's that is still running. Otherwise: `No running outcome of yours has that id. Copy a fresh report from the outcome and use its id.`
- `pathway:` may be given with `continues`. The new pipelines then follow that pathway under the pathway rules (no
  `stages:`, `tiers:` or parts; see [pathways.md](pathways.md)), and the pathway must be switched on. Leave it out to
  add pipelines with the standard stages.
- Each `## Pipeline:` section is added as a new pipeline, under the same rules as a first work order, and the
  person confirms it first. At most 5 pipelines in one order.
- `after:` may also name a pipeline the outcome already has. One that is neither there nor above it in the order is
  refused: `“<title>” starts after “<other>”, which is neither in this outcome nor above it in the work order. Correct its after: line, or remove it.`
- Do not repeat work that is `done`. Say in the brief what the earlier pipelines already did, and what is left.
- The person can paste it into **New Factory outcome**, or into **Paste a work order** on the outcome itself. There, a
  work order with no `continues:` line is taken as adding to that outcome; still write `continues:`, so it works in
  either place. There, a `project:` that is not the outcome's project is refused:
  `This work order is for “<project>”, and this outcome runs in “<project>”. Paste it into New Factory outcome to start it there, or ask your agent for one for this outcome.`

## Tell and Send back

A work order that continues an outcome may also correct pipelines that are running, beside its `## Pipeline:`
sections or instead of them:

- `## Tell: <pipeline title>`, then what to tell the pipeline's working agent, in plain text up to 8,000 bytes. It
  reaches the agent of the stage in hand for its next turn.
- `## Send back: <pipeline title> / <stage name>`, then why, in plain text up to 2,000 bytes. That stage and every
  stage after it is done again in a fresh session in the same folder and branch, and the agent is told your reason.
  The stage name is what follows the last ` / `, so a pipeline title may hold a slash.

A worked example, for an outcome whose `Export endpoint` pipeline is at its test stage:

```markdown
---
reet: work-order/1
continues: 0123456789abcdef0123456789abcdef
---

## Send back: Export endpoint / review

The review missed the permission check on shared reports. Check that a reader of another team's report is refused.

## Tell: Export endpoint

Use the existing CSV writer in internal/export; do not add a dependency.

## Pipeline: Export button

Add an Export CSV button to the reports page that calls GET /reports/{id}/export.csv.
```

How reet reads them:

- Titles and stage names are matched exactly, in any letter case, against the outcome as it stands when the work order
  is read. Use the titles and stage names the work report gives.
- At most one `## Tell:` and one `## Send back:` for each pipeline in one work order.
- They need `continues:`. A work order without it is refused at each such heading.
- Nothing is applied by pasting. The person sees each action as a row with its own tick, beside the stage the pipeline
  is at, and chooses. Approve applies the ticked ones in order: send backs, then tells, then new pipelines.
- Each action is tied to the stage the person was shown. If the pipeline has moved on by the time they approve, that
  action is not applied and reet says so; the others still are. Ask for a fresh work report if that happens.
- Inside these sections, as in a brief, use headings of level 4 or deeper; `---` and `###` headings are refused.
- Moving on, retrying, stopping, merging and approvals are not in a work order. The person does those in reet.

**Paste only.** Over MCP a work order with these sections is refused by `reet_start_outcome` and
`reet_add_pipelines`, and `reet_check_work_order` reports them with a note. A connected agent uses
`reet_tell_pipeline_agent` and `reet_send_pipeline_back` instead, under their own rules (see [mcp.md](mcp.md)).

### Refusals you will meet

From reading the work order:

- `## Tell: and ## Send back: steer an outcome that is already running, so the header needs continues: <outcome id>, with the id from its work report.`
- `Write this heading as ## Tell: <pipeline title>, with that spelling and letter case.` (for `## tell:` and the like)
- `Write this heading as ## Send back: <pipeline title> / <stage name>, with that spelling and letter case.`
- `Write this heading as ## Tell: <pipeline title>, with the pipeline's title as its work report gives it.`
- `Write this heading as ## Send back: <pipeline title> / <stage name>. The stage name is what follows the last “ / ”, so a pipeline title may hold a slash.`
- `This work order already tells “<title>” something, at line <n>. Merge them into one ## Tell: section.`
- `This work order already sends “<title>” back, at line <n>. Keep one ## Send back: section for it.`
- `Write what to tell the agent under this heading, or remove the heading.`
- `What to tell the agent is plain text of up to 8,000 UTF-8 bytes. Shorten it.`
- `Say why it is being sent back under this heading, in up to 2,000 UTF-8 bytes of plain text.`

From checking it against the outcome:

- `This outcome has no pipeline called “<title>”. Its pipelines are: <titles>.`
- `This outcome has <n> pipelines called “<title>”, so which one is meant cannot be told. Do this one on the Factory page.`
- `“<title>” has no “<stage>” stage. Its stages are: <stages>.`
- `“<title>” has not reached the <stage> stage yet. Send it back to the stage in hand, <stage>, or one before it.`
- `“<title>” is waiting for your delivery review. Send it back from the review, so the decision and its reasons are recorded.` (a tell is still allowed there)
- `“<title>” has finished or was stopped, so it cannot be told anything. Try it again on the Factory page first.` (or `sent back`)
- `“<title>” has no stage at work right now, so it cannot be told anything. Paste this again once it has started.` (or `sent back`)
- `“<title>” is waiting to merge, so it cannot be sent back from a pasted work order. Send it back on the Factory page.` (or `told anything`)
- `This outcome runs on YOLO, so its agents are not told anything or sent back from a pasted work order. Do it on the Factory page.`

When the person approves and the pipeline has moved on since: `That pipeline has moved on since the work order was read: it was at the <stage> stage and is now at the <stage> stage. Nothing was told.` (or `Nothing was sent back.`; a split stage names its part).
