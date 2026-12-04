- **Taking a skill off a stage that does not hold it says so**: `reet_choose_stage_skill` with `remove` now answers
  `applied: false` and "Nothing was changed: that skill is not on this stage." instead of saying it was taken off. The
  `agent` of `reet_start_outcome` is described as the outcome's own agent, used for a stage only when there is no saved
  crew for its tier.
