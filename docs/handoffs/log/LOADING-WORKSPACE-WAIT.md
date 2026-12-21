## LOADING-WORKSPACE-WAIT: loading-workspace measures the workspace's own skeleton (21 December 2026)

A fix to LOADING-WORKSPACE-FIX (#1298). On `main` at 076d7a1, the first run with that suite in CI, `terminal ui (3)`
failed in `loading-workspace` with "Cannot read properties of null (reading 'x')": the skeleton's own box was null.

#1298 made the suite open the page with `waitUntil: 'commit'` and hold the app's scripts until the boot shell was
measured. Before, `goto` waited for `load`, by which time the route's skeleton (`RouteSkeleton`) and Machines' chunk
skeleton had handed over to the workspace's own (`TerminalWorkspace`, "Loading your sessions"). Now the test could
measure during that handover, when one skeleton element is replaced by another and neither is on the page. It failed 2
of 3 runs on `main` here and 7 of 8 with four runs at once. Waiting for `load` again was not enough under load (the
chunk loads after it).

The suite now waits for the workspace's own skeleton by name, outside `.route-skeleton`. It passed 12 of 12 with four
runs at once and 1 of 1 alone. Without the skeleton fix of #1298 it still fails on "/sessions 390: toolbar moved
horizontally". Only the test changed.

**Not done:** the route's and the chunk's skeletons are no longer measured themselves; they draw the same component
(`WorkspaceSkeleton`) with the same inputs. No microVM code changed.
