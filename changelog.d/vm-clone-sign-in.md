- **A VM clones with the GitHub token its machine hands it**: when a machine's VMs are handed `GH_TOKEN`
  (`reet agent vm signin set GH_TOKEN` on the machine), a VM uses it to clone, fetch and list repositories. A VM handed
  none can still clone a public repository, and says it has no GitHub sign-in for any other. Machines that are not
  VMs are unchanged: they use their own `gh auth login`, and a `GH_TOKEN` in their environment is still not read.
