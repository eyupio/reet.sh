- **Finish a setup undo that stopped part way**: if Undo on a copied setup could not put every file back, press Undo
  again and it finishes the files left over, instead of refusing. The message now says so. The machine also clears
  the journals of undone copies, and of copies more than 90 days old, after each copy, and `reet setup prune
  --journals-older-than DAYS` does the same by hand.
