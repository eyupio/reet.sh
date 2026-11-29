- **The backup size limit is said before it is met**: the Backups page shows the largest copy this build takes (512 MiB)
  under Backup policy, and warns under Needs attention once the database is over four fifths of it. A copy that would
  pass the limit once sealed, and so could not be restored, is no longer taken: the run fails and says the size.
