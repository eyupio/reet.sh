- **Stop a Factory worker over MCP**: a new switch under Account → MCP access, Factory access, **May stop Factory
  workers**, off until you turn it on, lets a client end the running session of a pipeline that is **Not followed**
  with `reet_stop_pipeline_worker`, as **Stop the worker** does on the page: its history is kept and nothing else
  changes. It needs `confirm` and a `request_id`, and the same `request_id` sent again never asks twice. Reading one
  outcome now says whether each pipeline's session still runs (`session_state`).
