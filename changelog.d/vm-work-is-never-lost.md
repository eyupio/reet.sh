- **A reet microVM's work is never dropped quietly**: only the branch checked out in a copied folder comes back, so a VM
  with commits on another branch, in another worktree or in a repository inside the folder now stays, and reet names
  them. Git LFS files come back too. A machine that is removed or revoked while a VM holds such work says which VM and
  folder, and asks before it loses it. Run `reet agent vm prepare` on each machine for the parts inside the VM.
