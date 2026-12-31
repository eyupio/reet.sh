## PROJECT-VARS-1: a project's variables are kept on its machine, with routes to set them (31 December 2026)

Why. Part 1 of `docs/superpowers/plans/2026-12-31-project-variables.md`: storage and routes, with no page and no session
that uses a variable yet.

What changed. The machine keeps each project's variables in a private file (`internal/projectvars`) and sets or removes
them when asked by `project_vars`. The controller keeps names, sites and dates only (`project_variables`), behind
`GET`, `PUT` and `DELETE` on `/api/v2/folder-projects/{id}/variables`, for the owner's signed-in browser. Removing a
variable, its project, its machine or its account, or moving the project to another machine, has the old machine delete
the values. A removal asked for while the machine is away is sent when it connects, and one that a connected machine did
not answer is sent again every five minutes. A name is recorded as being removed before its value is sent, and is live
once the machine answers, so a lost answer or a restart leaves a removal that is owed.
`reet agent vars list|clear` works on the machine.
The first save for a project that has nothing on record there has the machine delete what it still holds for it, so a
machine removed while away and enrolled again does not bring old values back into use. The notices of a removed or
revoked machine, and the events of a removed machine or account, say what the machine may still hold.

Checked. Tests search the database, events, log and errors for a marker value. No real machine was connected to a real
controller for this.

Left. `sendVariableRemovals` must be called before a start of a project once starts carry variables (part 2). `heldBy` is
always empty. A project's edit answers with `message` when a move leaves variables on the old machine, and no page shows
it yet.

To carry on in a new session, start from [project-variables-continuation.md](../project-variables-continuation.md).
