- **A merged pull request ends its agent session**: when GitHub confirms a Factory pipeline's pull request was
  merged, even by someone else or after its branch was deleted, reet ends the session, stops following it and
  moves the pipeline on instead of letting the agent keep working.
