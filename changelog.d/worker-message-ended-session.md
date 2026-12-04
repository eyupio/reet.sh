- **A message to an ended session says so**: over MCP, `reet_send_worker_message` to a session that has ended now returns
  a blocked receipt saying "This session has ended, so it cannot take a message. No instruction was queued." instead of
  blaming the worker channel. Nothing is queued, as before. Gaffer, which messages a session the same way, says it too.
