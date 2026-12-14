- **A machine's VMs enrol by themselves**: `reet agent vm start NAME` now also enrols a new VM under the machine
  that hosts it. The VM asks its host over its own channel, the host asks the controller for a single-use code and
  hands it over the same way, and the VM starts its own agent with terminal access on, following its host's consent
  to file changes and its YOLO setting. Machines names a machine's VMs under its card; a VM is not a machine of its
  own, takes its host's skill mode, and is not offered updates. A VM started again is enrolled already. A VM made
  from a template prepared before this does not enrol until the template is prepared again, and a machine enrolled
  with a personal token, or on a controller without accounts, cannot have VMs enrolled. The first time a VM asks to
  enrol, the controller's database is marked as newer, and a reet older than this no longer opens it or a backup of
  it; a controller that never has VMs can still go back.
