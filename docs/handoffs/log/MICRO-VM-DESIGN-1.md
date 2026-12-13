## MICRO-VM-DESIGN-1: a design for agent sessions and Factory pipelines in a micro VM (13 December 2026)

Why. Nothing contains an agent session today: it runs as the machine agent's user with that user's files, sign-ins and
`sudo`, and a worktree is separation, not safety. The person wants unattended YOLO work to be safe to leave running on
a machine they also use for other things.

What changed. One document, `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, a draft for approval. No
code.

What the person decided, in order: the VM keeps the agent away from the machine (network open, sign-ins inside); it is
chosen at each start, on by default where the machine can; each VM is a throwaway machine enrolled under its host; a VM
starts from a template prepared once on the machine; the hypervisor is QEMU with KVM and passt. A machine set to VM only
refuses agents on the host and still runs plain shells and desks there.

Not checked. Nothing in the design has been run: the session had no `/dev/kvm`. Part 0 of the design is a spike on a
real Linux machine, and the hypervisor choice stands only if it passes. A renewed sign-in cannot simply be copied
into a VM (`internal/agentaccounts/renew.go`: a renewal token is spent once), so how one reaches a VM is one of the
spike's questions.

Next. The person approves the document, then a plan for part 0.
