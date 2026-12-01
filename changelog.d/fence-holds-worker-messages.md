- **A controller that has moved takes no worker messages over MCP**: after a controller was fenced for a move, an MCP
  client with write access could still send a worker message and be given a receipt, though the message would never be
  delivered and the new controller would never have it. It is now refused, as every other change is.
