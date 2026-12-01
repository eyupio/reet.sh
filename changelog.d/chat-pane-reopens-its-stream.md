- **A chat pane gets its chat back after the controller restarts**: when a proxy answered the chat's live connection
  with an error while the controller was restarting, the browser gave up on it for good, and the pane stayed on
  "Reconnecting to reet…" with Send off until the page was reloaded. The pane now opens the connection again by itself,
  a couple of seconds after the first failure and a little slower after each one, up to about half a minute.
