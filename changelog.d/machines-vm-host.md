- **Machines says whether a machine can host VMs**: a machine with VMs on (`reet agent vm on`) now tells its
  controller what `reet agent vm status` says there, and its card shows it: `Can run VMs`, with the template's age,
  the limits and the names of the keys and tokens its VMs are handed, or `Cannot run VMs yet` with what is missing. A
  machine with VMs off shows nothing. Names only: no key or token leaves the machine.
