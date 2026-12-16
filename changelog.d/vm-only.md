- **VM only machines**: `reet agent vm only on`, run on a machine with VMs on, makes it start agents in its reet
  microVMs and nowhere else. The machine itself refuses a new agent session or chat on it; shells, desks and agents
  already running carry on. Where a session is started, **On the machine** is no longer offered for that machine,
  and its card on **Machines** says it is VM only. `reet agent vm only off` undoes it. See
  [Sessions in reet microVMs](docs/reet-microvms.md#vm-only).
