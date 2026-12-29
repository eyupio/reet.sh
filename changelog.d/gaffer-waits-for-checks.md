- **Gaffer deals with GitHub's checks after the verify stage**: where Gaffer decides and every criterion passed, it now
  sends a delivery back by itself for a failing check, an open review thread or a change request, within the limit of 3
  send-backs. While required checks still run it waits for them, and then decides; after an hour the delivery is yours. The pipeline shows
  **Waiting for checks** meanwhile, and you can still decide yourself.
