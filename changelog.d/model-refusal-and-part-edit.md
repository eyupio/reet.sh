- **A model an agent refuses now says why**: when a chat does not start because the agent would not use the chosen
  model, the message carries the agent's own reason (a model that is gone, not paid for or unknown) instead of a
  bare "did not use the chosen model".
- **A controlling agent can change one part of a split stage**: `reet_set_pipeline_stage` takes `part`, so a part whose
  model would not start can be given another without touching the rest.
