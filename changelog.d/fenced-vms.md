- **Fenced VMs**: a machine's owner can fence its VMs with `reet agent vm fence on` (or the new last step of
  `reet agent vm setup`). A fenced VM has no network device, holds only stand-in keys, and reaches only the hosts the
  machine allows, through a proxy on the machine that swaps in the real key where one is routed. `reet agent vm allow`
  and `reet agent vm signin set NAME --to HOST` set the rules, and `reet agent vm start NAME --unfenced-once` pushes the
  work of a VM made before the fence.
