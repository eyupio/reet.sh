- **Clearer messages when a connected client has no session access**: a client that asks for a session it was not
  granted now hears which grant is missing (Context access to read, Worker access to message) and where to give it, and
  an empty list of granted sessions says the same. A refused worker message no longer says "Context access".
