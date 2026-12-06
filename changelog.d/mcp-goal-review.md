- **An agent over MCP can read why Gaffer needs you**: a pipeline whose goal needs you says "Read its latest review",
  but `reet_get_factory_outcome` gave no way to read it. The goal now carries `review`, Gaffer's latest review of the
  session (clipped to 2,000 characters), for a connection that may read session text.
