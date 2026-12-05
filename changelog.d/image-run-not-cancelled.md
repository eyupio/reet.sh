- **A newer merge no longer cancels the dev image build**: the `image` workflow used to cancel a run for the previous
  push to main when another merge arrived, so with merges coming faster than a run takes (about 45 minutes) the dev
  image was never published. A run for main now finishes, one newer run waits behind it, and the newest commit always
  publishes. Pull requests still cancel their own older runs.
