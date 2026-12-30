# For an agent connected over MCP

Use this route only if reet's tools are available to you. If they are not, print the work order for the person to
paste (see [SKILL.md](SKILL.md)). The tool descriptions your client shows are the authority on arguments; this page
only says which tool to use when.

| Tool | Use it to |
| --- | --- |
| `reet_check_work_order` | Check a work order without starting anything. Pass `work_order`, and `project_id` to check its crew against that project's machine; add `agent` (and `model`) to see who would run each stage and whether a start would be refused. Any connection on a writer account may call it. |
| `reet_list_crew_options` | See which agents, models and efforts a `crew:` line may name for a project. Pass `project_id`; add `agent` to page through every model that agent has. |
| `reet_start_outcome` | Start the outcome from a checked work order. Pass `work_order`, `project_id`, `agent` (the agent that runs the stages, such as `opencode`), `request_id` and `confirm: true` (see [Starting](#starting)). |
| `reet_add_pipelines` | Add the pipelines of a `continues` work order to that outcome. Pass `work_order`, `outcome_id` and `confirm: true`. |
| `reet_get_work_report` | Read an outcome as a work report. Pass `outcome_id`. |
| `reet_list_factory_projects` | Find the project a work order should run in. |
| `reet_list_pathways` | See which saved pathways are on, before naming one. |
| `reet_list_factory`, `reet_get_factory_outcome` | Read an outcome's state in full. |

The other Factory tools (stop, archive, retry, send back, tell an agent, merge approval) are the person's controls. Use one only
when the person asked for exactly that.

## Starting

A start looks like this. `request_id` is required: 32 lowercase hexadecimal characters that you choose for this start.

```json
{
  "work_order": "---\nreet: work-order/1\nobjective: Add CSV export to the billing API.\n---\n\n## Pipeline: Export endpoint\n\nAdd GET /invoices/export.csv with tests.\n\n### Criteria\n- It returns CSV\n",
  "project_id": "PROJECT_ID",
  "agent": "opencode",
  "request_id": "6f1c0e2a9b8d4c7e5a3f2b1d0c9e8a7f",
  "confirm": true
}
```

- Choose a new `request_id` for each outcome you mean to start, and remember it.
- If the call is not answered (a timeout or a lost connection), send the same call again with the same `request_id`. If it
  had started, the answer is that outcome with `applied: false`, and nothing more starts. A new `request_id` would start a
  second outcome.
- A refusal starts nothing and keeps nothing. Fix what it names and send the start again.

## A valid work order is not always a start

`ok: true` means the text is a valid work order. It does not mean a start will go ahead. Read `would_start` for that.

- `## Tell:` and `## Send back:` sections are valid only when the person pastes the work order into reet. Over MCP,
  `reet_start_outcome` and `reet_add_pipelines` refuse a work order that has them. The check lists them under `steering`,
  answers `would_start: false` and gives the refusal in `start_refusal`, whether or not you passed `agent` and
  `project_id`. To steer over MCP, use `reet_tell_pipeline_agent` and `reet_send_pipeline_back`, and remove the sections.
- A work order with `continues:` is for `reet_add_pipelines`, never `reet_start_outcome`.
- Anything else that would stop a start (the machine, the crew, folder trust, room, access) is in `start_refusal` only
  when you pass `agent` and `project_id`.

## What the check answers

`reet_check_work_order` answers `ok` (true or false), `problems`, `plan`, and sometimes `project_id`, `pathway_id` and
`note`.

- `problems` is a list of `{line, text}`; line 0 is about the whole text. Fix every one and check again. When there
  are any, `ok` is false and `plan` is empty.
- `plan` has one entry per pipeline: its `title`, its `stages` (each with `kind`, `name`, a `part` for a split stage
  and a `tier` only when the order gave one), the number of `criteria` and, when it has one, the title it starts `after`. A pipeline on a pathway lists the
  pathway's stage names.
- `note` says what reet could not match, such as an unknown project, and, if you gave `crew`, whether this connection
  may have it applied. With `project_id` it also says, with the line, when a crew model ends in something that is not
  an effort the agent offers (`gpt-6.1-sol/extreme`), which was read as part of the model name. That is advice only:
  correct the effort if you meant one. The start goes ahead as written.
- With `project_id`, `crew` answers `allowed` (whether this connection may choose the crew) and `problems`: each
  agent, model or effort the project's machine cannot take, with what to choose from. It is there even when the order
  has no crew.
- With `project_id` and `agent` (and `model`, as `reet_start_outcome` takes them) the check does what a start does short
  of saving anything. Each stage in `plan` then says its `agent`, `model`, `effort` and `backup_agent`, and
  `skills` (each skill's `id`, `name` and `revision`; never its text) and `would_start` says whether a start would go ahead. When it would not, `start_refusal` is the sentence a start would
  give: an agent the machine cannot run, a crew it cannot take, a stage the saved crew or a pathway puts on an agent it cannot run,
  Antigravity without folder trust (an MCP start cannot give it), no room for the pipelines, a connection without management access, a fenced controller, remote sessions off. `ok` is still only about whether the order reads.
  A stage whose tier the work order's crew named, where that crew is not applied, also has `requested` (the agent,
  model, effort and any backups the crew asked for) and `changed` (why it runs on something else). The check also answers `limits`
  (`max_reviews` and `hours` the start takes, and `from`, which says where they come from) and `environment` (`project`,
  `folder`, `in_vm`, `approvals` and
  `folder_trust`).
- Besides the format, the check refuses a pathway that is not switched on, and a `continues` that is not a running
  outcome of the person's: `No running outcome of yours has that id. Copy a fresh report from the outcome and use its id.`

## Reading a report

`reet_get_work_report` answers `{report}`, the work report as Markdown (see [work-report.md](work-report.md)). Handovers and
criteria are in it only for a connection with management scope.
Handovers are included only for a management connection.

## Rules that differ from paste

Each refusal below starts nothing.

- With `work_order`, do not also pass `pipelines`, `objective` or `pathway`: `Give a work order or these arguments, not both. Nothing was started.`
- `project_id`, `agent`, `model`, `confirm` and `request_id` stay arguments. The header's `project`, if present, must
  name the project of `project_id` (for `reet_add_pipelines`, the outcome's project), in any letter case.
- `continues` given to `reet_start_outcome` is refused: use `reet_add_pipelines`. Given to `reet_add_pipelines`, it must
  equal `outcome_id`.
- Problems in the work order come back as `The work order has problems: line N: text ...`. Fix them and send it again.
- `crew:` is applied by `reet_start_outcome` only when the person switched on **May choose the crew for Factory work**
  for this connection. Then every first choice and backup must be one the machine can take (see `reet_list_crew_options`
  and [tiers-and-crew.md](tiers-and-crew.md)), or the start is refused, naming the item: `The work order's crew cannot be applied: <problems> reet_list_crew_options lists what this
  machine can run. Nothing was started.` On success the note says the crew was applied for this outcome only. Without
  the switch the crew is not applied, the note says so, and the tiers and the person's saved crew decide.
- `reet_add_pipelines` never takes a crew. With the switch on, a work order with `crew:` is refused there: give the
  stages a tier with `tiers:` instead.
- Acceptance criteria in the order are kept on their pipelines.
- Pass `confirm: true` only when the person asked you to start exactly this work. Every start needs a `request_id`; keep
  it to retry (see [Starting](#starting)).
- An outcome started over MCP has ordinary approvals, never YOLO, no folder trust and the person's usual limits (those
  they last started an outcome with in reet, else 12 reviews and 24 hours), and every pipeline stops at Ready to merge. You cannot change that, and no work order can ask for it.
