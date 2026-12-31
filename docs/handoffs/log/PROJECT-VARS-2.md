## PROJECT-VARS-2: sessions on the machine get their project's variables (31 December 2026)

Why. Part 2 of `docs/superpowers/plans/2026-12-31-project-variables.md`: agents, terminals and chats that reet opens for a
project on its own machine. MicroVMs are part 3 and the page is part 4.

What changed. A start, a switch and a reconnect carry the project and the names the controller lists
(`project-vars-start-v1`), and the machine reads the values from its own store as the process starts. A name that is
listed and cannot be read, or a removal that is still owed, refuses the start. Names that choose an agent's account,
provider, settings or approvals are refused, at the save and at every start. `GET .../variables` says which sessions
still run with a value that was replaced or removed (`heldBy`).
A chat hides its values on the machine before anything is sent (`internal/terminalagent/hide.go`): a whole value of 8
characters or more reads `[hidden: NAME]`, also when it is split between pieces or escaped in JSON. History goes into a
chat only when the machine knows which values it may hold; otherwise it is left out and the chat says so.

Checked. The reviews of each task and of the whole, and what each found, are summed up in the pull request. Tests search
the controller's database, events and log for a marker value that a scripted agent printed. No real agent, machine,
macOS or KVM host was used: that is task 14.

Left. What chat text can still show is listed in the design ("What this does not protect") and in `SECURITY.md`. The
rest is under "Known and left" in the page below.

To carry on in a new session, start from [project-variables-continuation.md](../project-variables-continuation.md).
