## MICRO-VM-7: a VM enrols under its host at its first boot (14 December 2026)

Why. The seventh slice of part 1 of `docs/superpowers/specs/2026-12-13-micro-vm-sessions-design.md` ("Enrolling it"),
the machine's half of MICRO-VM-5. Until now nothing asked for a child code, so no VM could reach its controller. The
plan is `docs/superpowers/plans/2026-12-14-micro-vm-guest-enrolment.md`.

What changed.

- The VM's channel carries a second question (`internal/vmhost/signins.go`). A guest asks `reet-enrol?`; its host
  answers with an enrolment (the controller's address, a single-use code, the host's consent to file changes and its
  YOLO setting) or with `reet-enrol no`; the guest says `reet-enrol ok`, `reet-enrol unfinished` (enrolled, and a
  later step failed) or `reet-enrol failed`, and does not wait past ten seconds to say it. `Serve` is the host's
  end of both questions and ends, as before, when the guest says it has its sign-ins. A host with no sign-ins now
  answers that question with none, so a guest is not left waiting.
- `reet agent vm start` always serves the channel. The host asks its controller for the code
  (`POST /api/v2/sync/vm-enrolments`) only when the guest asks, once a start, so a VM started again spends none. It
  then says `NAME is enrolled as NAME.HOST.`, the controller's refusal in the controller's words, that the guest
  was handed an enrolment and did not enrol, or that it is enrolled and did not finish setting itself up, the last
  two with the path of its console log. A new VM that answers and does not ask to enrol came from a template that
  cannot: `start` says so and names `reet agent vm prepare`.
- The guest (`reet agent vm take-signins`, the unit `reet-signins.service` the template already has) first looks for
  its user's enrolment file. Without one it asks, and runs as `ubuntu`, in order: `reet agent enroll` (the code in
  `REET_ENROL_CODE`, never an argument), `reet agent terminal enable`, `reet agent terminal yolo off` when the host's
  is off, `reet agent service install`. It stops at the first that fails and tells its host. Sign-ins are taken
  either way. The environment it gives them has the user's own shell (from `/etc/passwd`) and `LANG=C.UTF-8`,
  because the services keep the environment they are installed with.
- The template's unit now waits for the network and for `ubuntu`'s service manager, and may take five minutes.
- Help, the command reference and a changelog fragment (`changelog.d/agent-vm-enrols.md`), which also says what
  MICRO-VM-5 left to say: the database is marked newer the first time a VM asks to enrol.

Decided on the way, and open to being changed.

- The guest enrols with the commands a person would run, not a second way to enrol. It runs them as its user by
  setting the process's user itself, with exactly the environment it needs.
- The host's consent and YOLO setting are taken once, at enrolment. A later change on the host does not reach a VM.
- A first boot whose later step fails is not tried again at the next boot: the VM is enrolled, perhaps with no agent
  running, until it is destroyed, and `start` says exactly that. A VM is throwaway. The step most likely to fail on
  a slow first boot is `service install`, which gives the agent eight seconds to answer.
- Nothing a guest sends is printed by its host, and a guest's `ok` counts only after it was handed an enrolment.
- Sign-ins do not reach a VM's sessions yet. The services' environment is fixed when they are installed and sign-ins
  are kept in memory only, so that needs its own design; it is the next slice on the machine.

Checked. `internal/vmhost/enrol_channel_test.go`: an enrolment handed once though asked for three times, a host with
none and one refused, a guest that never asks, a guest's own words not acted on (the guard switched off fails it), a
long line that ends in the question dropped whole, the three things a guest says of itself, a guest not kept waiting
to say them, an enrolment without a server or a code neither handed nor taken. `internal/scan/agent_vm_test.go`:
the host's request
(path, body, the machine's id and secret) and what it hands over; each way a VM is not enrolled, the VM running after
each; no code spent for a guest that does not ask; the guest's four commands, their order, user and environment, the
code in no argument and no output, also not the end of it where a long answer is cut; an enrolled guest asking for
nothing; the enrol step failing and a later one; a silent host; a new VM that does not ask, and one started again. The
prepare script's unit. One fresh review of the whole branch: no critical finding; five fixed, each with a test that
fails with the fix switched off. The suites of `internal/vmhost` and `internal/scan`, with the race detector for the
new tests.

Not checked. No real VM: nothing here has KVM. The whole path (a guest's unit, the network inside it, `ubuntu`'s
service manager at boot, the services starting) has only been tested as commands in order.

For the owner, on the machine with KVM, once it and its controller run this. The machine must be enrolled with a code
(not a personal token) on a controller with accounts.

1. `reet agent vm prepare --agent claude` (the template needs this reet inside it).
2. `reet agent vm start vm-test`. Within about a minute it should say `vm-test is enrolled as vm-test.<machine>.`
3. Machines should name `vm-test` under the machine's card, and nowhere as a machine of its own.
4. If it says the VM did not enrol, the last lines of the console log it names say which step failed.
5. `reet agent vm stop vm-test`, then `start` again: it should say only `Started vm-test.` and spend no code.

Known and left.

- `reet agent vm destroy` does not remove the VM's record on the controller, and Machines offers no way to. The
  name cannot enrol again (the controller answers that a machine with that name is enrolled) until the host is
  removed or the slice that ends VMs lands. Use a new name for each VM until then.
- A machine enrolled with a personal token, and one on a controller without accounts, is refused by the controller
  at each start, in the controller's words. The VM runs, not enrolled.
- A host older than its template does not know the enrolment question: the guest asks for a minute, then goes on.
  A template with no unit at all says nothing: `start` waits two minutes and says the VM did not answer.
- A controller slow to answer the host is read as a guest that did not ask, and `start` then asks about the
  template. `start` says "It is running" without looking, and "did not enrol" also when it only stopped waiting.
- The unit's five minutes are less than the guest's own limits added up, so a very slow first boot is cut short.
- A VM's agent is refused some of what a machine's agent asks for by itself (the inventory scan among them) and logs
  that each cycle. The slice that starts sessions in VMs should quieten it.
- The whole conversation shares the two minutes `start` waits. A guest slow to reach the network can be enrolled
  after `start` has stopped listening; it then gets no sign-ins, and `start` says it was handed an enrolment and
  did not enrol though it later does.
- What MICRO-VM-6 left still stands: a VM of a host that follows Core gets no library skills, and the fence leaves
  VMs out.

Next. The controller's "make a VM" operation and sessions in VMs (the project run precheck and start-by-name must
read `SyncAgentsWithVMsFor`); sign-ins reaching a VM's sessions; then ending, keeping and showing VMs.
