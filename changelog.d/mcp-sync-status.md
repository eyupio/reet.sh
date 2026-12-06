- **Assistants can check and fix sync**: `reet_get_sync_status` says whether each machine has caught up with your
  library, which skills failed and why, and which skills were found on a machine but are not in the library yet.
  `reet_sync_action` retries failed skills on a machine, or keeps or archives the new ones. A refused retry says why.
