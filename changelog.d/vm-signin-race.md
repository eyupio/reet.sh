- **A new reet microVM clones a private repository**: the clone could start before the VM had written the sign-ins it
  was handed, and say there was no GitHub sign-in that can read the repository. Run `reet agent vm prepare` on the
  machine after updating reet, as the fix is in the template.
