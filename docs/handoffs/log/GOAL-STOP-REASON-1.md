## GOAL-STOP-REASON-1: A stopped goal keeps its reason and stays stopped (22 December 2026)

Seen in checkpoint C's trial. When nobody answered an agent's request in time, the pipeline said so ("waited for you until it
expired") for a third of a second. Gaffer then followed again and stopped again with "The working model stopped or failed",
and repeated that about every 70 seconds (seen in Activity from at least 11:02 to 11:09 UTC) until the person resumed.

A goal that needs the person follows again when its session holds events newer than Gaffer's last review. The agent's own stop is
such an event, so the stop the goal had just told of released it. `reviewStoppedGoal` (`internal/gaffer/goals.go`) no longer
counts a stop as progress when it is no newer than the goal's last change. A later stop, a new turn or a session that is
working releases the goal as before, and so does access that holds again.

`TestAnApprovalThatExpiredIsSaidToHaveExpiredAndAResumeCarriesOn` now looks twice more after the stop. It fails without the change.
