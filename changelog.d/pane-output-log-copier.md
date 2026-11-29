- **A pane's output log is written by reet itself**: the machine's tmux now starts reet to copy a pane's output, where
  it used to start a shell command. reet opens the log file without following a link and writes only to its own
  private file, so the file cannot be swapped for a link while a log starts, and the 64 MiB limit no longer depends on
  the machine's shell. If reet's binary has gone from the machine, the log is refused.
