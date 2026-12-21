- **A machine is not filled up by its reet microVMs**: no VM starts when memory or disk is nearly gone, space a VM frees
  goes back to the machine, its console log and downloaded images are trimmed, and limits stop at the CPUs and memory the
  machine has. A VM paused by a full disk is said to be paused in `reet agent vm status`.
