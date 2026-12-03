- **A connected AI client can see who would run each stage before it starts anything**: `reet_check_work_order` now takes
  the `agent` (and `model`) that `reet_start_outcome` takes. With a project, each stage in its plan then says which
  agent, model and effort would run it, and `would_start` says whether a start would go ahead, with `start_refusal`
  giving the start's own sentence when it would not. Nothing is saved.
