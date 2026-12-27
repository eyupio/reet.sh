## VM-TEMPLATE-UPDATE-1: a machine makes its VM template again after an update (27 December 2026)

**Why.** A VM runs the reet in its template. An update changed the machine's reet and not the template's, so VMs started
afterwards kept bugs the machine no longer had, such as the stuck OpenCode queue of QUEUE-STUCK-IDLE-1.

**What.** The rebuild VM-TEMPLATE-REBUILD-1 runs for a missing agent now also runs when the template's recorded reet
(`TemplateReet`) is not this machine's (`vmKeepTemplate`). The rest makes that safe to do often:

- The version compared is the binary's on disk, not the running process's: it is what a rebuild puts in, so one rebuild
  always settles it. It is asked once for each file, as the report runs every five seconds (`vmVersionOf`).
- `prepare` reads the version before it builds. Read after, an update during the build would record the new reet for a
  template that holds the old one, and nothing would ever put it right.
- A restart stops a rebuild first (`vmRebuild.hold`). The process is replaced and its children live on, so the new reet
  would find another prepare running, fail and wait an hour.
- A template from the owner's `--image` is recorded (`TemplateImage`) and left alone, as one with `--setup` is. One made
  before that was recorded counts as the owner's where the machine never fetched a stock image.
- A failure is forgotten once the template needs nothing, so one made by hand clears it. Machines now shows a failure,
  and a button, with no agent missing too.
- A locked machine does not try: prepare refuses, and the wait after a failure would outlast the lock.

Tests: `internal/scan/agent_vm_agents_test.go`, `web/src/lib/vmHost.test.mjs`, `web/tests/machine-vm-host.e2e.mjs`.

**Known.** On the dev channel every update makes a template: its packages and agents downloaded again, and a build VM for
several minutes. An earlier template's disk stays while a VM made from it exists. An `--image` template made before this,
on a machine that had fetched the stock image too, is made again from the stock one.

**Not checked.** No real VM was built: this needs KVM. **Next**, if wanted: hand a VM the machine's reet when it starts,
which would also reach VMs that are stopped and started, and need no rebuild for reet itself.

**Along the way.** `desks.e2e.mjs` failed once in CI on the first command bar step. It focused the field while it was
still off, waiting for the terminal to connect, so the focus was lost. The step now waits for the field, as the phone one
does. Delaying the socket's `ready` by 300 ms fails it without the wait and passes with it.
