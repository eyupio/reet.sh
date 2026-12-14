- **Keys and tokens for a machine's VMs**: `reet agent vm signin set NAME`, run on the machine, asks for a value (an
  API key, a token) without showing it, or takes it piped in, and each VM started from then on is handed it as `NAME`
  over the VM's own channel. In the VM it is kept in memory only, so no disk and no template holds it.
  `reet agent vm signin remove NAME` stops that, and `reet agent vm status` lists the names, never the values. A VM
  made from a template prepared before this takes none until the template is prepared again. Sessions in a VM, which
  will use them, come later.
