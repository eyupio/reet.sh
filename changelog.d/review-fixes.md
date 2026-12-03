- **Pages say what failed instead of guessing**: a page that could not read its data says so with **Try again**, rather
  than showing an empty list or a blank form, and a dropped connection is described in plain words. Closing the
  terminal beside a chat no longer ends its shell, merging tags asks first, and an ended chat keeps its unsent words.
- **Admin actions ask first**: disabling an account, resetting a password and revoking tokens ask before they run.
- **Lists stay private**: a skill no longer shows the name of a list you cannot open, a list cannot be handed to a
  disabled account, and a disabled account can be taken out of a team.
- **Backups**: `reet backup run` exits with an error when nothing reached a destination, and a restore is refused while
  an import is waiting.
