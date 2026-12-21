- **A pipeline without acceptance criteria waits for its required checks before it merges**: once its merge is
  approved, or it may merge by itself, the merge stage starts only when the checks the project requires (every check,
  unless the project names some) have passed on GitHub. A check still running makes it wait; a failing one takes the
  merge approval back and names the check, under Ready to merge. Review threads and change requests are left to the
  merge stage, as before.
