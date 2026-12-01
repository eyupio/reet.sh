- **Settings in `.env` now reach the container**: the Compose file passed on a fixed list of settings and `reet install`
  saved another, so a setting in neither was read from `.env` and then ignored. The one that mattered was
  `REET_TRUSTED_PROXIES`: behind a reverse proxy every visitor shared the proxy's address, so anyone could keep an
  account out of sign-in with a few wrong passwords a minute. `REET_SIGNUP`, `REET_SUPPORT_DESK`, `REET_CONTACT_EMAIL`,
  `REET_MAINTENANCE`, `REET_RELAY_MAP_URL`, `REET_REMOTE_TERMINALS` and three backup settings now reach a Compose
  server, and `reet install` saves them, with `REET_PUBLIC_URL` and the single sign-on settings. Update
  `docker-compose.yml`, then run `docker compose up -d` to apply what you set before.
