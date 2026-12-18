- **VMs keep running when the agent restarts**: on a machine with systemd, each microVM's programs now run in a scope
  of their own, so restarting or updating the reet agent no longer stops the VMs it started. A VM started by an
  older reet stops once, at the restart that updates it.
