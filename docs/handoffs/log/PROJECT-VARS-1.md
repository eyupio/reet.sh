## PROJECT-VARS-1: a project's variables are kept on its machine, with routes to set them (31 December 2026)

Why. Part 1 of `docs/superpowers/plans/2026-12-31-project-variables.md`: storage and routes, with no page and no session
that uses a variable yet.

What changed. The machine keeps each project's variables in a private file (`internal/projectvars`) and sets or removes
them when asked by `project_vars`. The controller keeps names, sites and dates only (`project_variables`), behind
`GET`, `PUT` and `DELETE` on `/api/v2/folder-projects/{id}/variables`, for the owner's signed-in browser. Removing a
variable, its project or its machine, or moving the project to another machine, has the old machine delete the values.
A removal asked for while the machine is away is sent when it connects. `reet agent vars list|clear` works on the machine.

Checked. Tests search the database, events, log and errors for a marker value. No real machine was connected to a real
controller for this.

Left. `sendVariableRemovals` must be called before a start of a project once starts carry variables (part 2). `heldBy` is
always empty. A removal whose answer is lost while the machine stays connected waits for its next connection or report.
A save whose answer is lost may leave a value on the machine that the controller does not list; the next save of that
name replaces it, and removing the last listed variable of the project deletes it.
