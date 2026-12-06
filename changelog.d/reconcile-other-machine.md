- **A scan can no longer rename another machine**: `reet scan --reconcile` on a machine whose hostname is the same as
  another enrolled machine's is now refused, with a message saying so, instead of renaming that other machine. Scan
  without `--reconcile` to report the second machine under its own name.
