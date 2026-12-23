- **A session opened as a reet microVM starts has its sign-ins**: in the first seconds after `reet agent vm start`, an
  agent session or a clone could begin without them. It now waits for the VM to have them. Run `reet agent vm prepare`
  on the machine after updating reet, as this is in the template.
