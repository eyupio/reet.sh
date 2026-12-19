- **A Factory pipeline set to work in a microVM never starts on the machine itself**: if its VM is not ready, the pipeline stops with the
  reason instead of starting in the project's folder. A stage on a destroyed VM now says the VM was destroyed instead of waiting for it.
