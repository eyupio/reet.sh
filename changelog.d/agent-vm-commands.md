- **Virtual machines on a machine, a first step**: `reet agent vm`, run on a Linux machine with KVM, says whether the
  machine can host virtual machines and what is missing if it cannot, sets how many may run at once and how large each
  is, and starts, stops and destroys one made from a template the machine holds. It is off until `reet agent vm on`.
  `stop` keeps the VM's disk, so `start` boots it again as it was; `destroy --confirm` deletes it. `reet agent lock
  --end-sessions` now shuts running VMs down too. Nothing in reet starts a session in a VM yet, and reet does not make
  the template yet: both come later.
