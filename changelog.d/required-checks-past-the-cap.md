- **Required checks past the first 40**: a machine reads at most 40 checks of a pull request. It now reports the checks
  a project names as required ahead of the others, so a pull request with more checks no longer keeps a Factory merge
  waiting on a required check it did not report. A machine still on an older reet keeps the wait, and the note now says
  the check may be past its first 40 and to update reet on that machine.
