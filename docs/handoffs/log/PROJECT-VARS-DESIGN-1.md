## PROJECT-VARS-DESIGN-1: a design and plan for project variables (31 December 2026)

Why. An agent in a microVM could not read a token set on its machine, and the only way to hand one over covers every VM
on the machine and no plain terminal. The person asked for projects to hold their own variables, with security first.

What changed. `docs/superpowers/specs/2026-12-31-project-variables-design.md`, approved by the person, and
the plan `docs/superpowers/plans/2026-12-31-project-variables.md`. Nothing is built.

Checked. Each statement about today's code was read against it, and a reviewer read the design as its builder. That
found two ways a value could reach the wrong place (the No YOLO folder rule matches too much, and the fence's proxy goes
on sending a removed value) and both are answered in the design.

Left. All of the building, in four pull requests, then a run on a real KVM host. No code was run.
