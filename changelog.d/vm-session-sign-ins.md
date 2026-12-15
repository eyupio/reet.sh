- **Agents in a VM get the keys and tokens the VM was handed**: an agent started on a VM, in a terminal or as a chat,
  has each value named with `reet agent vm signin set NAME` in its environment under that name. With `GH_TOKEN`
  handed, git in the session can also push to GitHub with it. A value is never written to the VM's disk and never
  appears among a process's arguments. A Codex chat signs in with a handed `OPENAI_API_KEY` from a login folder
  kept in memory. A name the session already has, such as `PATH`, is not replaced. Machines
  that are not VMs, and plain shells anywhere, are unchanged.
