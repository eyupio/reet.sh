- **Run each Factory pipeline in its own reet microVM**: on a machine that can host VMs, New Factory outcome now has a
  **Runs** choice, **On the machine** unless you pick **In a reet microVM**. Each pipeline then gets a microVM of its
  own when its first stage starts, and keeps it for its later stages. Approving is refused when the machine has too
  few free places. Outcomes started from a work order or over MCP still run on the machine.
