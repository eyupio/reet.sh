## MICRO-VM-DESIGN-1: a design for agent sessions and Factory pipelines in a micro VM (13 December 2026)

Why. Nothing contains an agent session today: it runs as the machine agent's user with that user's files, sign-ins and
`sudo`, and a worktree is separation, not safety. The person wants unattended YOLO work to be safe to leave running on
a machine they also use for other things.

What changed. Two documents: the design, `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md`, and the plan
for its spike, `docs/superpowers/plans/2026-12-13-micro-vm-spike.md`. No code.

What the person decided, in order: the VM keeps the agent away from the machine (network open, sign-ins inside); it is
chosen at each start, on by default where the machine can; each VM is a throwaway machine enrolled under its host; a VM
starts from a template prepared once on the machine; the hypervisor is QEMU with KVM and passt. A machine set to VM only
refuses agents on the host and still runs plain shells and desks there.

Not checked. Nothing has been run with KVM: the session had no `/dev/kvm`. reet in a guest and a sign-in in a guest
have not been tried at all. Part 0 of the design is a spike on a
real Linux machine, and the hypervisor choice stands only if it passes. A renewed sign-in cannot simply be copied
into a VM (`internal/agentaccounts/renew.go`: a renewal token is spent once), so how one reaches a VM is one of the
spike's questions.

Tried without KVM, in a container, as an ordinary user: a stock Ubuntu image boots under QEMU 8.2.2 with passt and a
qcow2 overlay; the guest cannot reach the host's loopback with passt's gateway mapping off, and can with it on; a line
from the host reaches the guest over a virtio-serial port; `microvm` boots only with its kernel and initrd loaded
directly. The base image was unchanged afterwards.

Next. The person approved the document. `docs/superpowers/plans/2026-12-13-micro-vm-spike.md` is the plan for part 0;
it needs a real Linux machine with KVM, and the person for an enrolment code and their sign-ins.

After the spike. Tasks 1 to 3 ran with KVM (`MICRO-VM-SPIKE-1`), and the design was corrected once from them: part 1
uses QEMU's ordinary machine type, because `microvm` hung with KVM and the ordinary one starts in under 9 seconds; the
host joins QEMU and passt with a connected socket pair, because passt refused a listening socket under Ubuntu's
confinement; and a machine agent that is root must not leave QEMU as root. That was then shown on a root agent with
KVM (`MICRO-VM-SPIKE-2`), so a root agent may host VMs. The machine's public address was taken out of the spike's write-up; it
is still in the branch's earlier commit.
