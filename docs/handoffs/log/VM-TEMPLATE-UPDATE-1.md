## VM-TEMPLATE-UPDATE-1: a machine makes its VM template again after an update (27 December 2026)

**Why.** A VM runs the reet in its template. An update changed the machine's reet and not the template's, so VMs started
afterwards still had bugs the machine no longer did: a fixed OpenCode queue still stuck in every new VM.

**What.** The rebuild VM-TEMPLATE-REBUILD-1 runs for a missing agent now also runs when the template's recorded reet
(`TemplateReet`) is not this machine's (`vmKeepTemplate`). The rest makes that safe to do often:

- The version compared is the binary's on disk, not the running process's: it is what a rebuild puts in, so one rebuild
  always settles it. It is asked once for each file, as the report runs every five seconds (`vmVersionOf`).
- `prepare` reads the version before it builds. Read after, an update during the build would record the new reet for a
  template that holds the old one, and nothing would ever put it right.
- A restart stops a rebuild first (`vmRebuild.hold`). The process is replaced and its children live on, so the new reet
  would find another prepare running, fail and wait an hour.
- A template from the owner's `--image` is recorded (`TemplateImage`) and left alone, as one with `--setup` is.
- A failure is forgotten once the template needs nothing, so one made by hand clears it.

Tests: `internal/scan/agent_vm_agents_test.go`, `web/src/lib/vmHost.test.mjs`.

**Known.** On the dev channel every update makes a template: a download of about what the first took, and a build VM for
several minutes. An earlier template's disk stays while a VM made from it exists. An `--image` template made before this
is not known to be one and is made again from the stock image.

**Not checked.** No real VM was built: this needs KVM. **Next**, if wanted: hand a VM the machine's reet when it starts,
which would also reach VMs that are stopped and started, and need no rebuild for reet itself.
