- **A machine makes its own VM template**: `reet agent vm prepare`, run on the machine, fetches a pinned stock Ubuntu
  image and checks it against a checksum reet holds, boots it once, and installs this machine's own reet, tmux, git
  and the GitHub CLI in it. `--agent claude` also installs Claude Code; `--setup FILE` runs a script of yours in it
  for anything else. Running it again replaces the template: VMs made earlier keep the one they were made from.
  `reet agent vm status` says when the template was made. No sign-in goes into a template.
