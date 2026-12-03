- **`reet agent stop` and `reet agent status` right after the agent starts**: they no longer mistake an agent that is
  still starting for an older process without local control. They wait a few seconds for it to answer.
