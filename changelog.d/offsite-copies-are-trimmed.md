- **Off-site backups are trimmed after every run, whatever is kept here**: keeping every copy on this machine (a count
  of 0) also stopped the destinations being trimmed after a run, so a destination set to keep 14 grew until someone
  pressed **Apply retention now**. Each destination now keeps its own count after every backup.
