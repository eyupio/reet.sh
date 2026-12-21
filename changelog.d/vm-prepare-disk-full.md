- **A full disk stops a template build at once**: when this machine's disk fills while `reet agent vm prepare` builds
  the template, the build VM was paused and the command sat silent for 30 minutes. It now stops within seconds, says
  the disk is most likely full and how much is free, and keeps the template you had.
