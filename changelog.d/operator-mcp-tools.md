- **An AI client can see what needs you**: over MCP, `reet_list_machines` says which machines are online, locked or
  paused, with their last health report. The Factory list says which pipelines wait for you and why, and whether an
  outcome is working, waiting for you, finished or stopped; `settled` only ever meant that nothing is left to start.
  One stage's whole handover can be read with `handover_stage`, every Factory read carries `read_at`, and the
  objective is clipped unless `full_objective` is passed. `reet_list_environments` lists the most recently seen
  first, with `compact` and `seen_within_days`. Skill recommendations no longer match on words like "find", and
  offer a skill held twice once. A machine with terminal access on that stays disconnected for ten minutes sends
  its owner a notification, **Machine went offline**, which can be turned off under Notifications.
