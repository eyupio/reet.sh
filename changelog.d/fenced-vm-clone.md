- **A project from GitHub starts in a fenced reet microVM**: with VMs fenced, a session from a project or repository
  failed with "Couldn't clone … on vm-…", because reet's own clone in the VM did not use the fence's proxy. Clones,
  fetches and the GitHub CLI that reet runs in a fenced VM now go out through it.
