- **Fenced VMs download from GitHub, and one upload cannot stall the rest**: a new fence allows GitHub's release downloads
  and Git LFS files. On a machine that is fenced already, run `reet agent vm allow add HOST` for
  `release-assets.githubusercontent.com`, `github-cloud.githubusercontent.com` and `github-cloud.s3.amazonaws.com`. An
  upload to a slow server no longer holds up everything else in the VM. After the next `reet agent vm prepare`, a VM's
  clock follows its machine's.
