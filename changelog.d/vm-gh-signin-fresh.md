- **VMs get this machine's current GitHub sign-in**: when `GH_TOKEN` was handed to VMs from this machine's `gh` login,
  each VM start reads `gh auth token` again, so signing in to `gh` again no longer leaves VMs on the old token. A token
  you typed or piped in yourself is never replaced, and a signed-out `gh` leaves the one kept in place.
