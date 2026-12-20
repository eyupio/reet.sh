- **Fenced VMs start with a network again**: a fenced reet microVM's connection to its machine's proxy stopped at once
  in the guest, so the VM could not enrol and reached nothing. Make the template again with
  `reet agent vm prepare --agent claude` (run `reet agent vm prepare --setup FILE` instead if you keep a script of
  your own); VMs made from the old template stay as they are.
