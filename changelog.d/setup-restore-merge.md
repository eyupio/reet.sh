- **Restore a setup without wiping a settings file**: `reet setup restore --apply` takes `--on-conflict merge`, and the
  restore prompt offers merge as its default. Where a file already exists, merge keeps its other settings and servers
  and changes only the saved ones. Replace still writes only the saved settings. A rollback copy is kept either way,
  and a file that is not valid is refused rather than rewritten.
