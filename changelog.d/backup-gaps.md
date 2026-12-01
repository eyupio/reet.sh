- **Three rare backup gaps are closed**: an off-site upload that ran out of time now cleans up its parts in the bucket
  instead of leaving them there, billed; two starts at the same moment with no backup key now share one key instead of
  the second replacing the first; and a restore that fails at its last step puts the old database back instead of
  leaving none.
