- **Let the Factory queue its work**: Your Factory crew in Gaffer settings has **Pipelines at once on a machine**. Past that
  many, a pipeline waits for its turn, says so, and starts by itself when one finishes or waits for you. Work that has begun
  goes first, then the oldest. The queue survives a restart, and an outcome that only waits no longer counts towards the
  three that may be starting. There is no limit until you set one.
