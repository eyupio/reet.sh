- **A connected AI client can put a finished outcome away**: the new `reet_archive_outcome` tool archives a finished
  Factory outcome, or brings it back with `archive: false`, as the Factory page does. An outcome that is still moving is
  refused: stop it with `reet_stop_outcome` first. It needs management scope and `confirm: true`, starts nothing, and
  its sessions are not closed.
