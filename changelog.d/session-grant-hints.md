- **Clearer messages when a connected client has no session access**: a client that asks for a session it was not
  granted now hears which grant is missing and where to give it (Session access, on its connection), and
  an empty list of granted sessions says the same. A refused worker message no longer says "Context access".
