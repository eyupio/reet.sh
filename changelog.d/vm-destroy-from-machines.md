- **Destroy a VM from Machines**: each VM named under its host on the Machines page has a **Destroy…** button. After
  you confirm, the host deletes the VM and its disk, and the VM leaves the list. Work on the VM that was not pushed is
  lost. If the host is not connected, is locked, is busy with another VM or runs an older reet, the page says so and
  the VM stays listed; `reet agent vm destroy NAME --confirm` on the host still works.
