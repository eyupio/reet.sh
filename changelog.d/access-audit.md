- **Sign-in, reset mail, activity and image tags are harder to misuse**: wrong guesses at an account from many addresses
  no longer keep its owner out, as the hourly cap now refuses wrong passwords only and the right one still signs in. One
  address is sent at most five reset mails an hour. Activity now records where a change came from by how it signed in
  (`ui` for a browser, `mcp` for the `/mcp` endpoint, and the new `token` for a personal API token) and no longer
  believes a header, so scripts and the stdio MCP bridge show as `token`; a row that cannot be written is always
  logged. `REET_EVENTS_KEEP_DAYS` sets how long activity is kept (365 days as before, `0` for ever). The `latest` image
  now moves only on a stable release and `dev` follows main, so `docker compose pull` no longer brings unreleased code.
