- **A backup that fails is no longer silent**: a scheduled backup that fails, or whose copy reaches no off-site
  destination, is recorded as failed and administrators get a **Scheduled backup failed** notification, once a day
  while it lasts. Restoring a copy held only off-site is given time in proportion to its size, where it had one
  minute, and a destination that cannot be reached is named instead of the copy being called missing. A release older
  than the database refuses to open it, shutdown waits for requests in flight, and `reet upgrade` keeps the newest
  three pre-upgrade database copies.
