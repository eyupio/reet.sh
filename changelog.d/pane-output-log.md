- **Log a desk pane's output to a file**: each pane's menu on a Desk has a switch, **Log output to a file**, off until
  you switch it on. Everything the pane prints, secrets included, is then written to a file on that pane's machine, in
  `~/.reet/desks/logs/` of the user reet runs as (mode 0600 in a 0700 folder), until you switch it off, the shell ends
  or the file reaches 64 MiB. The pane header says **Logging** while it runs and **Log full** when it stopped at the
  cap. The log never leaves the machine and reet never deletes it. A locked machine starts no log, a machine whose reet
  is too old shows the switch switched off and says so, and each switch on or off is in Activity.
  [How it works](docs/desks.md#logging-a-panes-output-to-a-file).
