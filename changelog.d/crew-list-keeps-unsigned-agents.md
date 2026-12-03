- **An agent with no sign-in found is no longer hidden from a work order's crew list**: it used to be left out of the
  crew an outside agent or a connected client may suggest, even when it was signed in with an API key the machine
  cannot see. It is now listed, marked `sign_in_not_found` over MCP, and a work order that names it is accepted. A stage
  on an agent that is truly signed out fails when it starts and can be retried.
